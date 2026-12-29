// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/example/clouddrive/internal/config"
	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/storage"
	"github.com/example/clouddrive/internal/transport"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Upload struct {
	RPC    transport.Caller
	Redis  *redis.Client
	Stores storage.Registry
}
type Session struct {
	Owner   string
	Name    string
	Hash    string
	Size    int64
	Total   int
	Backend string
}

var hashPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func sessionKey(id string) string     { return "upload:" + id }
func partKey(id string, i int) string { return path.Join("parts", id, strconv.Itoa(i)) }
func (s Upload) session(ctx context.Context, id, user string) (Session, error) {
	var v Session
	if _, err := uuid.Parse(id); err != nil {
		return v, fmt.Errorf("invalid upload id")
	}
	data, err := s.Redis.Get(ctx, sessionKey(id)).Bytes()
	if err != nil {
		return v, err
	}
	if err = json.Unmarshal(data, &v); err != nil {
		return v, err
	}
	if v.Owner != user {
		return v, fmt.Errorf("upload not owned")
	}
	return v, nil
}
func (s Upload) Handle(ctx context.Context, c transport.Command) (any, error) {
	if c.UserID == "" {
		return nil, fmt.Errorf("user required")
	}
	v, err := decode[domain.FileInput](c)
	if err != nil {
		return nil, err
	}
	switch c.Operation {
	case "instant":
		return s.instant(ctx, c.UserID, v)
	case "claim":
		return s.claim(ctx, c.UserID, v)
	case "init":
		if !hashPattern.MatchString(v.Hash) || !validName(v.Name) || v.Size <= 0 || v.Size > 1<<40 || v.Total != int((v.Size+config.MaxChunk-1)/config.MaxChunk) {
			return nil, fmt.Errorf("invalid upload metadata")
		}
		if _, err := s.Stores.Get(v.Backend); err != nil {
			return nil, err
		}
		id := uuid.NewString()
		session := Session{c.UserID, v.Name, v.Hash, v.Size, v.Total, v.Backend}
		data, err := json.Marshal(session)
		if err != nil {
			return nil, err
		}
		if err := s.Redis.Set(ctx, sessionKey(id), data, 24*time.Hour).Err(); err != nil {
			return nil, err
		}
		return map[string]string{"upload_id": id}, nil
	case "status":
		if _, err := s.session(ctx, v.UploadID, c.UserID); err != nil {
			return nil, err
		}
		parts, err := s.Redis.SMembers(ctx, sessionKey(v.UploadID)+":parts").Result()
		return parts, err
	case "part":
		sess, err := s.session(ctx, v.UploadID, c.UserID)
		if err != nil {
			return nil, err
		}
		if v.Index < 0 || v.Index >= sess.Total {
			return nil, fmt.Errorf("invalid part index")
		}
		expected := int64(config.MaxChunk)
		if v.Index == sess.Total-1 {
			expected = sess.Size - int64(v.Index)*config.MaxChunk
		}
		if int64(len(v.Data)) != expected {
			return nil, fmt.Errorf("invalid part length")
		}
		// Content-addressed parts make concurrent retries safe.
		sum := sha256.Sum256(v.Data)
		digest := hex.EncodeToString(sum[:])
		store, err := s.Stores.Get(sess.Backend)
		if err != nil {
			return nil, err
		}
		key := partKey(v.UploadID, v.Index) + "/" + digest
		if err = store.Put(ctx, key, bytes.NewReader(v.Data), expected); err != nil {
			return nil, err
		}
		if err = s.Redis.HSet(ctx, sessionKey(v.UploadID)+":objects", strconv.Itoa(v.Index), key).Err(); err != nil {
			return nil, err
		}
		if err = s.Redis.SAdd(ctx, sessionKey(v.UploadID)+":parts", v.Index).Err(); err != nil {
			return nil, err
		}
		_ = s.Redis.Expire(ctx, sessionKey(v.UploadID)+":objects", 24*time.Hour).Err()
		_ = s.Redis.Expire(ctx, sessionKey(v.UploadID)+":parts", 24*time.Hour).Err()
		return map[string]bool{"stored": true}, nil
	case "complete":
		return s.complete(ctx, v.UploadID, c.UserID)
	default:
		return nil, fmt.Errorf("unknown upload operation")
	}
}
func validName(name string) bool {
	return !strings.ContainsAny(name, `\`) && strings.IndexFunc(name, unicode.IsControl) < 0 && name != "" && len(name) <= 255 && path.Base(name) == name && name != "." && name != ".."
}
func (s Upload) complete(ctx context.Context, id, user string) (any, error) {
	type completion struct {
		Owner string
		File  domain.File
	}
	var saved completion
	cached, cacheErr := s.Redis.Get(ctx, "completed:"+id).Bytes()
	if cacheErr == nil {
		if err := json.Unmarshal(cached, &saved); err != nil || saved.Owner != user {
			return nil, fmt.Errorf("invalid completion")
		}
		return saved.File, nil
	}
	if cacheErr != redis.Nil {
		return nil, cacheErr
	}
	sess, err := s.session(ctx, id, user)
	if err != nil {
		return nil, err
	}
	// The lease limits concurrent finalization across replicas.
	lock := sessionKey(id) + ":lock"
	token := uuid.NewString()
	ok, err := s.Redis.SetNX(ctx, lock, token, 5*time.Minute).Result()
	if err != nil || !ok {
		return nil, fmt.Errorf("upload is busy")
	}
	ctx, release := holdLease(ctx, s.Redis, lock, token)
	defer release()
	parts, err := s.Redis.HGetAll(ctx, sessionKey(id)+":objects").Result()
	if err != nil {
		return nil, err
	}
	if len(parts) != sess.Total {
		return nil, fmt.Errorf("upload incomplete")
	}
	store, err := s.Stores.Get(sess.Backend)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "clouddrive-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	for i := 0; i < sess.Total; i++ {
		key, ok := parts[strconv.Itoa(i)]
		if !ok {
			return nil, fmt.Errorf("missing part")
		}
		r, err := store.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(io.MultiWriter(tmp, hash), r)
		closeErr := r.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	if hex.EncodeToString(hash.Sum(nil)) != sess.Hash {
		return nil, fmt.Errorf("file hash mismatch")
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	key := "blobs/" + sess.Hash
	if err = store.Put(ctx, key, tmp, sess.Size); err != nil {
		return nil, err
	}
	var file domain.File
	err = s.RPC.Call(ctx, "database", "file.register", user, domain.FileInput{Name: sess.Name, Hash: sess.Hash, Size: sess.Size, Backend: sess.Backend, ObjectKey: key, RequestID: id}, &file)
	if err != nil {
		return nil, err
	}
	// Keep the result for retrying clients. MySQL also deduplicates by request ID.
	result, _ := json.Marshal(completion{Owner: user, File: file})
	if err := s.Redis.Set(ctx, "completed:"+id, result, 24*time.Hour).Err(); err == nil {
		_ = s.Redis.Del(ctx, sessionKey(id), sessionKey(id)+":parts", sessionKey(id)+":objects").Err()
	}
	// Staging objects expire via bucket lifecycle rules.
	return file, nil
}

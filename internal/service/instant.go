// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"time"

	"github.com/example/clouddrive/internal/domain"
	"github.com/google/uuid"
)

type Sample struct {
	Offset int64 `json:"offset"`
	Length int64 `json:"length"`
}
type Challenge struct {
	Owner   string   `json:"owner"`
	Hash    string   `json:"hash"`
	Name    string   `json:"name"`
	Nonce   string   `json:"nonce"`
	Samples []Sample `json:"samples"`
}

// A hash alone never grants access to another user's file.
func (s Upload) instant(ctx context.Context, user string, v domain.FileInput) (any, error) {
	if !hashPattern.MatchString(v.Hash) || !validName(v.Name) {
		return nil, fmt.Errorf("invalid file")
	}
	var blob domain.File
	if err := s.RPC.Call(ctx, "database", "blob.get", user, v, &blob); err != nil {
		return nil, err
	}
	if blob.Hash == "" {
		return map[string]any{"found": false}, nil
	}
	var owned bool
	if err := s.RPC.Call(ctx, "database", "file.existing", user, v, &owned); err != nil {
		return nil, err
	}
	if owned {
		var f domain.File
		err := s.RPC.Call(ctx, "database", "file.reuse", user, v, &f)
		return map[string]any{"found": true, "reused": err == nil, "file": f}, err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ch := Challenge{Owner: user, Hash: v.Hash, Name: v.Name, Nonce: hex.EncodeToString(nonce)}
	length := int64(64)
	if blob.Size < length {
		length = blob.Size
	}
	if length <= 0 {
		return nil, fmt.Errorf("invalid blob size")
	}
	for i := 0; i < 3; i++ {
		offset, err := rand.Int(rand.Reader, big.NewInt(blob.Size-length+1))
		if err != nil {
			return nil, err
		}
		ch.Samples = append(ch.Samples, Sample{offset.Int64(), length})
	}
	id := uuid.NewString()
	data, err := json.Marshal(ch)
	if err != nil {
		return nil, err
	}
	if err = s.Redis.Set(ctx, "challenge:"+id, data, 2*time.Minute).Err(); err != nil {
		return nil, err
	}
	return map[string]any{"found": true, "challenge_id": id, "nonce": ch.Nonce, "samples": ch.Samples}, nil
}
func (s Upload) claim(ctx context.Context, user string, v domain.FileInput) (any, error) {
	if _, err := uuid.Parse(v.ChallengeID); err != nil {
		return nil, fmt.Errorf("invalid challenge")
	}
	key := "challenge:" + v.ChallengeID
	// Consume only after checking ownership, so another user cannot invalidate the challenge.
	data, err := s.Redis.Get(ctx, key).Bytes()
	if err != nil {
		return nil, err
	}
	var ch Challenge
	if err = json.Unmarshal(data, &ch); err != nil || ch.Owner != user {
		return nil, fmt.Errorf("invalid challenge")
	}
	if _, err = s.Redis.GetDel(ctx, key).Result(); err != nil {
		return nil, err
	}
	if len(v.Proofs) != len(ch.Samples) {
		return nil, fmt.Errorf("invalid proof")
	}
	var blob domain.File
	if err = s.RPC.Call(ctx, "database", "blob.get", user, domain.FileInput{Hash: ch.Hash}, &blob); err != nil {
		return nil, err
	}
	store, err := s.Stores.Get(blob.Backend)
	if err != nil {
		return nil, err
	}
	for i, sample := range ch.Samples {
		r, err := store.GetRange(ctx, blob.ObjectKey, sample.Offset, sample.Length)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		_, _ = h.Write([]byte(ch.Nonce))
		_, err = io.CopyN(h, r, sample.Length)
		_ = r.Close()
		if err != nil {
			return nil, err
		}
		expected := hex.EncodeToString(h.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(expected), []byte(v.Proofs[i])) != 1 {
			return nil, fmt.Errorf("invalid proof")
		}
	}
	var f domain.File
	err = s.RPC.Call(ctx, "database", "file.register", user, domain.FileInput{Hash: ch.Hash, Name: ch.Name, Size: blob.Size, Backend: blob.Backend, ObjectKey: blob.ObjectKey}, &f)
	return map[string]any{"found": true, "reused": err == nil, "file": f}, err
}

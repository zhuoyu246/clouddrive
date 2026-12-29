// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package storage

import (
	"context"
	"fmt"
	"io"
	"net/url"

	oss "github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Store interface {
	Put(context.Context, string, io.Reader, int64) error
	Get(context.Context, string) (io.ReadCloser, error)
	GetRange(context.Context, string, int64, int64) (io.ReadCloser, error)
	Delete(context.Context, string) error
}
type Registry map[string]Store

func (r Registry) Get(name string) (Store, error) {
	s, ok := r[name]
	if !ok {
		return nil, fmt.Errorf("unknown storage backend")
	}
	return s, nil
}

type Ceph struct {
	Client *minio.Client
	Bucket string
}

func NewCeph(endpoint, access, secret, bucket string, secure bool) (*Ceph, error) {
	c, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(access, secret, ""), Secure: secure})
	return &Ceph{Client: c, Bucket: bucket}, err
}
func (s *Ceph) Put(ctx context.Context, key string, r io.Reader, n int64) error {
	_, err := s.Client.PutObject(ctx, s.Bucket, key, r, n, minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return err
}
func (s *Ceph) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.Client.GetObject(ctx, s.Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err = obj.Stat(); err != nil {
		obj.Close()
		return nil, err
	}
	return obj, nil
}
func (s *Ceph) Delete(ctx context.Context, key string) error {
	return s.Client.RemoveObject(ctx, s.Bucket, key, minio.RemoveObjectOptions{})
}

type AliOSS struct{ Bucket *oss.Bucket }

func NewAliOSS(endpoint, access, secret, bucket string) (*AliOSS, error) {
	if _, err := url.ParseRequestURI(endpoint); err != nil {
		return nil, err
	}
	c, err := oss.New(endpoint, access, secret)
	if err != nil {
		return nil, err
	}
	b, err := c.Bucket(bucket)
	return &AliOSS{Bucket: b}, err
}

func (s *AliOSS) Put(ctx context.Context, key string, r io.Reader, n int64) error {
	const mib int64 = 1 << 20
	if n <= 64*mib {
		return s.Bucket.PutObject(key, r, oss.ContentLength(n), oss.WithContext(ctx))
	}
	// Keep the part count within the OSS limit of 10,000.
	partSize := int64(8 * mib)
	if minimum := (n + 9999) / 10000; minimum > partSize {
		partSize = ((minimum + mib - 1) / mib) * mib
	}
	upload, err := s.Bucket.InitiateMultipartUpload(key, oss.WithContext(ctx))
	if err != nil {
		return err
	}
	completed := false
	defer func() {
		if !completed {
			_ = s.Bucket.AbortMultipartUpload(upload)
		}
	}()
	var parts []oss.UploadPart
	for remaining, number := n, 1; remaining > 0; number++ {
		size := partSize
		if remaining < size {
			size = remaining
		}
		part, err := s.Bucket.UploadPart(upload, io.LimitReader(r, size), size, number, oss.WithContext(ctx))
		if err != nil {
			return err
		}
		parts = append(parts, part)
		remaining -= size
	}
	_, err = s.Bucket.CompleteMultipartUpload(upload, parts, oss.WithContext(ctx))
	completed = err == nil
	return err
}
func (s *AliOSS) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.Bucket.GetObject(key, oss.WithContext(ctx))
}
func (s *AliOSS) Delete(ctx context.Context, key string) error {
	return s.Bucket.DeleteObject(key, oss.WithContext(ctx))
}

func (s *Ceph) GetRange(ctx context.Context, key string, offset, length int64) (io.ReadCloser, error) {
	if offset < 0 || length <= 0 {
		return nil, fmt.Errorf("invalid range")
	}
	opts := minio.GetObjectOptions{}
	if err := opts.SetRange(offset, offset+length-1); err != nil {
		return nil, err
	}
	obj, err := s.Client.GetObject(ctx, s.Bucket, key, opts)
	if err != nil {
		return nil, err
	}
	if _, err = obj.Stat(); err != nil {
		obj.Close()
		return nil, err
	}
	return obj, nil
}
func (s *AliOSS) GetRange(ctx context.Context, key string, offset, length int64) (io.ReadCloser, error) {
	if offset < 0 || length <= 0 {
		return nil, fmt.Errorf("invalid range")
	}
	return s.Bucket.GetObject(key, oss.Range(offset, offset+length-1), oss.WithContext(ctx))
}

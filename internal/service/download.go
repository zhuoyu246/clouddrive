// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"fmt"
	"io"

	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/storage"
	"github.com/example/clouddrive/internal/transport"
)

type Download struct {
	RPC    transport.Caller
	Stores storage.Registry
}
type RangeRequest struct {
	ID     string
	Offset int64
}
type RangeResult struct {
	File domain.File
	Data []byte
}

func (s Download) Handle(ctx context.Context, c transport.Command) (any, error) {
	v, err := decode[RangeRequest](c)
	if err != nil {
		return nil, err
	}
	if c.UserID == "" || v.Offset < 0 || c.Operation != "read" {
		return nil, fmt.Errorf("invalid download request")
	}
	var f domain.File
	if err = s.RPC.Call(ctx, "database", "file.get", c.UserID, domain.FileInput{ID: v.ID}, &f); err != nil {
		return nil, err
	}
	if v.Offset > f.Size {
		return nil, fmt.Errorf("offset out of range")
	}
	store, err := s.Stores.Get(f.Backend)
	if err != nil {
		return nil, err
	}
	if v.Offset == f.Size {
		return RangeResult{File: f}, nil
	}
	length := int64(1 << 20)
	if f.Size-v.Offset < length {
		length = f.Size - v.Offset
	}
	r, err := store.GetRange(ctx, f.ObjectKey, v.Offset, length)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	return RangeResult{File: f, Data: data}, err
}

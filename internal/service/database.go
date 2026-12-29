// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"

	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/repository"
	"github.com/example/clouddrive/internal/transport"
)

func decode[T any](cmd transport.Command) (T, error) {
	var v T
	err := json.Unmarshal(cmd.Data, &v)
	return v, err
}

type Database struct{ Repo *repository.MySQL }
type UserRecord struct {
	ID    string
	Email string
	Hash  string
}

func (s Database) Handle(ctx context.Context, c transport.Command) (any, error) {
	if len(c.Operation) >= 4 && c.Operation[:4] == "job." {
		return s.job(ctx, c)
	}
	switch c.Operation {
	case "user.create":
		v, err := decode[UserRecord](c)
		if err != nil {
			return nil, err
		}
		return s.Repo.CreateUser(ctx, v.Email, v.Hash)
	case "user.get":
		v, err := decode[domain.Credentials](c)
		if err != nil {
			return nil, err
		}
		u, err := s.Repo.UserByEmail(ctx, v.Email)
		return UserRecord{u.ID, u.Email, u.PasswordHash}, err
	case "blob.get":
		v, err := decode[domain.FileInput](c)
		if err != nil {
			return nil, err
		}
		blob, err := s.Repo.GetBlob(ctx, v.Hash)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.File{}, nil
		}
		return blob, err
	case "file.existing":
		v, err := decode[domain.FileInput](c)
		if err != nil {
			return nil, err
		}
		return s.Repo.Existing(ctx, c.UserID, v.Hash)
	case "file.reuse", "file.register":
		v, err := decode[domain.FileInput](c)
		if err != nil {
			return nil, err
		}
		return s.Repo.RegisterFile(ctx, c.UserID, v, c.Operation == "file.reuse")
	case "file.get":
		v, err := decode[domain.FileInput](c)
		if err != nil {
			return nil, err
		}
		return s.Repo.GetFile(ctx, c.UserID, v.ID)
	case "file.move":
		v, err := decode[domain.FileInput](c)
		if err != nil {
			return nil, err
		}
		return nil, s.Repo.MoveBlob(ctx, c.UserID, v.ID, v.Backend, v.ObjectKey)
	default:
		return nil, fmt.Errorf("unknown database operation")
	}
}

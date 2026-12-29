// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/transport"
	"golang.org/x/crypto/bcrypt"
)

type Account struct{ RPC transport.Caller }

func (s Account) Handle(ctx context.Context, c transport.Command) (any, error) {
	v, err := decode[domain.Credentials](c)
	if err != nil {
		return nil, err
	}
	v.Email = strings.ToLower(strings.TrimSpace(v.Email))
	if _, err := mail.ParseAddress(v.Email); err != nil || len(v.Email) > 254 || len(v.Password) < 8 || len(v.Password) > 72 {
		return nil, fmt.Errorf("invalid email or password length")
	}
	switch c.Operation {
	case "register":
		hash, err := bcrypt.GenerateFromPassword([]byte(v.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		var id string
		err = s.RPC.Call(ctx, "database", "user.create", "", UserRecord{Email: v.Email, Hash: string(hash)}, &id)
		return map[string]string{"id": id}, err
	case "login":
		var u UserRecord
		if err := s.RPC.Call(ctx, "database", "user.get", "", v, &u); err != nil {
			return nil, fmt.Errorf("invalid credentials")
		}
		if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(v.Password)) != nil {
			return nil, fmt.Errorf("invalid credentials")
		}
		return map[string]string{"id": u.ID}, nil
	default:
		return nil, fmt.Errorf("unknown account operation")
	}
}

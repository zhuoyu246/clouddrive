// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package domain

import "time"

type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
}
type File struct {
	ID        string    `json:"id"`
	Hash      string    `json:"hash"`
	Size      int64     `json:"size"`
	Name      string    `json:"name"`
	Backend   string    `json:"backend"`
	ObjectKey string    `json:"object_key"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type FileInput struct {
	RequestID   string   `json:"request_id,omitempty"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Hash        string   `json:"hash"`
	Size        int64    `json:"size"`
	Backend     string   `json:"backend"`
	ObjectKey   string   `json:"object_key"`
	Data        []byte   `json:"data,omitempty"`
	UploadID    string   `json:"upload_id"`
	Index       int      `json:"index"`
	Total       int      `json:"total"`
	ChallengeID string   `json:"challenge_id"`
	Proofs      []string `json:"proofs"`
	Target      string   `json:"target"`
}

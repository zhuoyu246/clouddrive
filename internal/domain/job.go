// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package domain

import "time"

type Job struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	FileID      string    `json:"file_id"`
	Target      string    `json:"target"`
	Status      string    `json:"status"`
	Attempts    int       `json:"attempts"`
	Error       string    `json:"error,omitempty"`
	NextAttempt time.Time `json:"next_attempt"`
	LeaseUntil  time.Time `json:"lease_until"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
type JobUpdate struct {
	Attempts int    `json:"attempts"`
	ID       string `json:"id"`
	Error    string `json:"error"`
}

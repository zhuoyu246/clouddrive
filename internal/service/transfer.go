// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/messaging"
	"github.com/example/clouddrive/internal/storage"
	"github.com/example/clouddrive/internal/transport"
)

type Transfer struct {
	RPC    transport.Caller
	Stores storage.Registry
	Broker messaging.Broker
}

func (s Transfer) Handle(ctx context.Context, c transport.Command) (any, error) {
	v, err := decode[domain.FileInput](c)
	if err != nil {
		return nil, err
	}

	if c.UserID == "" {
		return nil, fmt.Errorf("user required")
	}
	if c.Operation == "status" {
		var job domain.Job
		err = s.RPC.Call(ctx, "database", "job.get", c.UserID, domain.JobUpdate{ID: v.ID}, &job)
		return job, err
	}
	if c.Operation != "enqueue" {
		return nil, fmt.Errorf("invalid transfer")
	}
	if _, err = s.Stores.Get(v.Target); err != nil {
		return nil, err
	}
	var job domain.Job
	err = s.RPC.Call(ctx, "database", "job.create", c.UserID, domain.Job{FileID: v.ID, Target: v.Target}, &job)
	return job, err
}

// Dispatch periodically publishes durable pending jobs. Duplicate messages are safe to claim.
func (s Transfer) Dispatch(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		var jobs []domain.Job
		callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := s.RPC.Call(callCtx, "database", "job.due", "", nil, &jobs)
		cancel()
		if err == nil {
			for _, job := range jobs {
				pubCtx, stop := context.WithTimeout(ctx, 15*time.Second)
				err = s.Broker.Publish(pubCtx, messaging.Transfer{JobID: job.ID})
				if err == nil {
					err = s.RPC.Call(pubCtx, "database", "job.dispatched", "", domain.JobUpdate{ID: job.ID}, nil)
				}
				stop()
				if err != nil {
					slog.Warn("job dispatch failed", "job_id", job.ID)
				}
			}
		} else if ctx.Err() == nil {
			slog.Warn("job scan failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (s Transfer) Process(ctx context.Context, t messaging.Transfer) error {
	if t.JobID == "" {
		return fmt.Errorf("missing job id")
	}
	var job domain.Job
	if err := s.RPC.Call(ctx, "database", "job.claim", "", domain.JobUpdate{ID: t.JobID}, &job); err != nil {
		return err
	}
	if job.ID == "" {
		return nil
	}
	err := s.move(ctx, messaging.Transfer{UserID: job.UserID, FileID: job.FileID, Target: job.Target})
	update := domain.JobUpdate{ID: job.ID, Attempts: job.Attempts}
	if err != nil {
		update.Error = "object transfer failed"
		slog.Warn("transfer attempt failed", "job_id", job.ID, "attempt", job.Attempts)
	}
	return s.RPC.Call(ctx, "database", "job.finish", "", update, nil)
}

// Process is idempotent for repeated deliveries. Source objects are retained for safe recovery.
func (s Transfer) move(ctx context.Context, t messaging.Transfer) error {
	var f domain.File
	if err := s.RPC.Call(ctx, "database", "file.get", t.UserID, domain.FileInput{ID: t.FileID}, &f); err != nil {
		return err
	}
	if f.Backend == t.Target {
		return nil
	}
	src, err := s.Stores.Get(f.Backend)
	if err != nil {
		return err
	}
	dst, err := s.Stores.Get(t.Target)
	if err != nil {
		return err
	}
	r, err := src.Get(ctx, f.ObjectKey)
	if err != nil {
		return err
	}
	defer r.Close()
	tmp, err := os.CreateTemp("", "clouddrive-transfer-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), r)
	if err != nil {
		return err
	}
	if n != f.Size || hex.EncodeToString(hash.Sum(nil)) != f.Hash {
		return fmt.Errorf("size mismatch")
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err = dst.Put(ctx, f.ObjectKey, tmp, n); err != nil {
		return err
	}
	return s.RPC.Call(ctx, "database", "file.move", t.UserID, domain.FileInput{ID: f.ID, Backend: t.Target, ObjectKey: f.ObjectKey}, nil)
}

// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"fmt"

	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/transport"
)

func (s Database) job(ctx context.Context, c transport.Command) (any, error) {
	v, err := decode[domain.JobUpdate](c)
	if err != nil {
		return nil, err
	}
	switch c.Operation {
	case "job.create":
		input, err := decode[domain.Job](c)
		if err != nil {
			return nil, err
		}
		return s.Repo.CreateJob(ctx, c.UserID, input.FileID, input.Target)
	case "job.get":
		return s.Repo.GetJob(ctx, c.UserID, v.ID)
	case "job.due":
		return s.Repo.DueJobs(ctx)
	case "job.dispatched":
		return nil, s.Repo.Dispatched(ctx, v.ID)
	case "job.claim":
		return s.Repo.ClaimJob(ctx, v.ID)
	case "job.finish":
		return nil, s.Repo.FinishJob(ctx, v.ID, v.Attempts, v.Error)
	default:
		return nil, fmt.Errorf("unknown job operation")
	}
}

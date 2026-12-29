// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package repository

import (
	"context"
	"errors"
	"time"

	"github.com/example/clouddrive/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type jobRow struct {
	ID            string `gorm:"primaryKey;size:36"`
	UserID        string `gorm:"size:36;index;not null"`
	FileID        string `gorm:"size:36;not null"`
	Target        string `gorm:"size:16;not null"`
	Status        string `gorm:"size:16;index;not null"`
	Attempts      int
	Error         string    `gorm:"size:512"`
	NextAttempt   time.Time `gorm:"index"`
	LeaseUntil    time.Time
	DispatchUntil time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func toJob(r jobRow) domain.Job {
	return domain.Job{ID: r.ID, UserID: r.UserID, FileID: r.FileID, Target: r.Target, Status: r.Status, Attempts: r.Attempts, Error: r.Error, NextAttempt: r.NextAttempt, LeaseUntil: r.LeaseUntil, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}
func (m *MySQL) CreateJob(ctx context.Context, user, file, target string) (domain.Job, error) {
	if _, err := m.GetFile(ctx, user, file); err != nil {
		return domain.Job{}, err
	}
	r := jobRow{ID: uuid.NewString(), UserID: user, FileID: file, Target: target, Status: "pending", NextAttempt: time.Now().UTC(), LeaseUntil: time.Unix(1, 0).UTC(), DispatchUntil: time.Unix(1, 0).UTC()}
	err := m.DB.WithContext(ctx).Create(&r).Error
	return toJob(r), err
}
func (m *MySQL) GetJob(ctx context.Context, user, id string) (domain.Job, error) {
	var r jobRow
	err := m.DB.WithContext(ctx).Where("id = ? AND user_id = ?", id, user).First(&r).Error
	return toJob(r), err
}
func (m *MySQL) DueJobs(ctx context.Context) ([]domain.Job, error) {
	var rows []jobRow
	now := time.Now().UTC()
	err := m.DB.WithContext(ctx).Where("((status = ? AND next_attempt <= ?) OR (status = ? AND lease_until <= ?)) AND dispatch_until <= ?", "pending", now, "running", now, now).Order("next_attempt").Limit(100).Find(&rows).Error
	jobs := make([]domain.Job, 0, len(rows))
	for _, r := range rows {
		jobs = append(jobs, toJob(r))
	}
	return jobs, err
}
func (m *MySQL) Dispatched(ctx context.Context, id string) error {
	return m.DB.WithContext(ctx).Model(&jobRow{}).Where("id = ? AND status IN ?", id, []string{"pending", "running"}).Update("dispatch_until", time.Now().UTC().Add(30*time.Second)).Error
}

// ClaimJob serializes competing consumers and recovers expired leases.
func (m *MySQL) ClaimJob(ctx context.Context, id string) (domain.Job, error) {
	var r jobRow
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&r).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		if r.Status == "done" || r.Status == "failed" || (r.Status == "running" && r.LeaseUntil.After(now)) || (r.Status == "pending" && r.NextAttempt.After(now)) {
			r.ID = ""
			return nil
		}
		if r.Attempts >= 5 {
			err := tx.Model(&r).Updates(map[string]any{"status": "failed", "error": "attempt limit exceeded"}).Error
			r.ID = ""
			return err
		}
		r.Status = "running"
		r.Attempts++
		r.LeaseUntil = now.Add(time.Hour)
		return tx.Model(&r).Updates(map[string]any{"status": r.Status, "attempts": r.Attempts, "lease_until": r.LeaseUntil}).Error
	})
	return toJob(r), err
}
func (m *MySQL) FinishJob(ctx context.Context, id string, attempt int, message string) error {
	updates := map[string]any{"status": "done", "error": ""}
	if message != "" {
		if len(message) > 500 {
			message = message[:500]
		}
		updates["error"] = message
		if attempt >= 5 {
			updates["status"] = "failed"
		} else {
			updates["dispatch_until"] = time.Unix(1, 0).UTC()
			updates["status"] = "pending"
			updates["next_attempt"] = time.Now().UTC().Add(time.Duration(1<<attempt) * time.Second)
		}
	}
	result := m.DB.WithContext(ctx).Model(&jobRow{}).Where("id = ? AND status = ? AND attempts = ?", id, "running", attempt).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("job lease lost")
	}
	return nil
}

// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Migrate applies ordered, repeatable schema steps under a MySQL advisory lock.
// MySQL DDL can commit implicitly, so each step must be safe to rerun after interruption.
func (m *MySQL) Migrate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := m.DB.DB()
	if err != nil {
		return err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked sql.NullInt64
	if err = conn.QueryRowContext(ctx, "SELECT GET_LOCK('clouddrive-schema-migration', 30)").Scan(&locked); err != nil {
		return err
	}
	if !locked.Valid || locked.Int64 != 1 {
		return fmt.Errorf("could not acquire schema migration lock")
	}
	defer func() {
		release, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = conn.ExecContext(release, "SELECT RELEASE_LOCK('clouddrive-schema-migration')")
	}()
	db := m.DB.WithContext(ctx)
	if err = db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version VARCHAR(64) PRIMARY KEY, applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)").Error; err != nil {
		return err
	}
	steps := []struct {
		version string
		models  []any
	}{
		{"001_core", []any{&userRow{}, &blobRow{}, &fileRow{}}},
		{"002_transfer_jobs", []any{&jobRow{}}},
	}
	for _, step := range steps {
		var count int64
		if err = db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE version = ?", step.version).Scan(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		if err = db.AutoMigrate(step.models...); err != nil {
			return fmt.Errorf("migration %s: %w", step.version, err)
		}
		if err = db.Exec("INSERT INTO schema_migrations (version) VALUES (?)", step.version).Error; err != nil {
			return err
		}
	}
	return nil
}

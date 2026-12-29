// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package repository

import (
	"context"
	"errors"
	"time"

	"github.com/example/clouddrive/internal/domain"
	"github.com/google/uuid"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type MySQL struct{ DB *gorm.DB }
type userRow struct {
	ID           string `gorm:"primaryKey;size:36"`
	Email        string `gorm:"uniqueIndex;size:254;not null"`
	PasswordHash string `gorm:"size:100;not null"`
}
type blobRow struct {
	Hash      string `gorm:"primaryKey;size:64"`
	Size      int64
	Backend   string `gorm:"size:16;not null"`
	ObjectKey string `gorm:"size:255;not null"`
}
type fileRow struct {
	RequestID *string `gorm:"uniqueIndex;size:36"`
	ID        string  `gorm:"primaryKey;size:36"`
	UserID    string  `gorm:"index;size:36;not null"`
	Hash      string  `gorm:"index;size:64;not null"`
	Name      string  `gorm:"size:255;not null"`
	Status    string  `gorm:"size:20;not null"`
	CreatedAt time.Time
}

func Open(dsn string) (*MySQL, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(50)
	pool.SetMaxIdleConns(10)
	pool.SetConnMaxLifetime(30 * time.Minute)
	pool.SetConnMaxIdleTime(5 * time.Minute)
	return &MySQL{DB: db}, nil
}
func (m *MySQL) CreateUser(ctx context.Context, email, hash string) (string, error) {
	row := userRow{ID: uuid.NewString(), Email: email, PasswordHash: hash}
	err := m.DB.WithContext(ctx).Create(&row).Error
	return row.ID, err
}
func (m *MySQL) UserByEmail(ctx context.Context, email string) (domain.User, error) {
	var r userRow
	err := m.DB.WithContext(ctx).Where("email = ?", email).First(&r).Error
	return domain.User{ID: r.ID, Email: r.Email, PasswordHash: r.PasswordHash}, err
}
func (m *MySQL) Existing(ctx context.Context, user, hash string) (bool, error) {
	var n int64
	err := m.DB.WithContext(ctx).Model(&fileRow{}).Where("user_id = ? AND hash = ? AND status = ?", user, hash, "ready").Count(&n).Error
	return n > 0, err
}

// RegisterFile commits the blob reference and user ownership together.
func (m *MySQL) RegisterFile(ctx context.Context, user string, f domain.FileInput, reuse bool) (domain.File, error) {
	row := fileRow{ID: uuid.NewString(), UserID: user, Hash: f.Hash, Name: f.Name, Status: "ready"}
	if f.RequestID != "" {
		var existing fileRow
		err := m.DB.WithContext(ctx).Where("request_id = ? AND user_id = ?", f.RequestID, user).First(&existing).Error
		if err == nil {
			return m.GetFile(ctx, user, existing.ID)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.File{}, err
		}
		row.RequestID = &f.RequestID
	}
	var blob blobRow
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if reuse {
			var count int64
			if err := tx.Model(&fileRow{}).Where("user_id = ? AND hash = ? AND status = ?", user, f.Hash, "ready").Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return errors.New("no owned file to reuse")
			}
		} else {
			candidate := blobRow{Hash: f.Hash, Size: f.Size, Backend: f.Backend, ObjectKey: f.ObjectKey}
			if err := tx.Where(blobRow{Hash: f.Hash}).FirstOrCreate(&candidate).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("hash = ?", f.Hash).First(&blob).Error; err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if err != nil && f.RequestID != "" {
		var existing fileRow
		if lookup := m.DB.WithContext(ctx).Where("request_id = ? AND user_id = ?", f.RequestID, user).First(&existing).Error; lookup == nil {
			return m.GetFile(ctx, user, existing.ID)
		}
	}
	return domain.File{ID: row.ID, Hash: blob.Hash, Size: blob.Size, Name: row.Name, Backend: blob.Backend, ObjectKey: blob.ObjectKey, Status: row.Status, CreatedAt: row.CreatedAt}, err
}
func (m *MySQL) GetFile(ctx context.Context, user, id string) (domain.File, error) {
	var f fileRow
	var b blobRow
	db := m.DB.WithContext(ctx)
	if err := db.Where("id = ? AND user_id = ? AND status = ?", id, user, "ready").First(&f).Error; err != nil {
		return domain.File{}, err
	}
	if err := db.Where("hash = ?", f.Hash).First(&b).Error; err != nil {
		return domain.File{}, err
	}
	return domain.File{ID: f.ID, Hash: b.Hash, Size: b.Size, Name: f.Name, Backend: b.Backend, ObjectKey: b.ObjectKey, Status: f.Status, CreatedAt: f.CreatedAt}, nil
}
func (m *MySQL) MoveBlob(ctx context.Context, user, id, backend, key string) error {
	f, err := m.GetFile(ctx, user, id)
	if err != nil {
		return err
	}
	return m.DB.WithContext(ctx).Model(&blobRow{}).Where("hash = ?", f.Hash).Updates(map[string]any{"backend": backend, "object_key": key}).Error
}

func (m *MySQL) GetBlob(ctx context.Context, hash string) (domain.File, error) {
	var b blobRow
	err := m.DB.WithContext(ctx).Where("hash = ?", hash).First(&b).Error
	return domain.File{Hash: b.Hash, Size: b.Size, Backend: b.Backend, ObjectKey: b.ObjectKey}, err
}

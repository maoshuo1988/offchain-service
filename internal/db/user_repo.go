package db

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(g *gorm.DB) *UserRepository {
	return &UserRepository{db: g}
}

// UpsertLogin ensures the user exists and updates login stats.
func (r *UserRepository) UpsertLogin(ctx context.Context, address string, now time.Time) (*User, error) {
	addr := strings.ToLower(address)

	var u User
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// lock row if exists
		err := tx.Where("address = ?", addr).First(&u).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				u = User{ID: UserIDFromAddress(addr), Address: addr, FirstLoginAt: now, LastLoginAt: now, LoginCount: 1}
				return tx.Create(&u).Error
			}
			return err
		}

		u.LastLoginAt = now
		u.LoginCount++
		return tx.Save(&u).Error
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepository) GetByAddress(ctx context.Context, address string) (*User, error) {
	addr := strings.ToLower(address)
	var u User
	if err := r.db.WithContext(ctx).Where("address = ?", addr).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

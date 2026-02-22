package db

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

type MarketRepository struct {
	db *gorm.DB
}

func NewMarketRepository(g *gorm.DB) *MarketRepository {
	return &MarketRepository{db: g}
}

// Create inserts a new market record.
// If the record already exists (same primary key or same tx hash), it returns nil.
func (r *MarketRepository) Create(ctx context.Context, m *Market) error {
	if r == nil || r.db == nil {
		return errors.New("nil db")
	}
	if m == nil {
		return errors.New("nil market")
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// idempotency by tx hash
		var existing Market
		if err := tx.Where("tx_hash = ?", m.TxHash).First(&existing).Error; err == nil {
			return nil
		}
		// create (may still conflict on PK)
		if err := tx.Create(m).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return nil
			}
			return err
		}
		return nil
	})
}

func (r *MarketRepository) ListNewest(ctx context.Context, limit int) ([]Market, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("nil db")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	var out []Market
	if err := r.db.WithContext(ctx).Order("created_at desc").Limit(limit).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

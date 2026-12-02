// Package store says what a store of stock can do.
package store

import (
	"context"

	"example.com/kura/pkg/money"
)

// Store keeps stock.
type Store interface {
	Value() int64
	Reserve(ctx context.Context, item string, price money.Yen) error
}

// New returns the default store.
func New() Store { return nil }

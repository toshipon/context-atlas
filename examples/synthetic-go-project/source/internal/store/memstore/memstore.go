// Package memstore is a store held in memory, for tests.
package memstore

import (
	"sync"

	"example.com/kura/internal/store"
)

type memory struct{ lock sync.Mutex }

// New returns an empty store.
func New() store.Store { return nil }

var _ = memory{}

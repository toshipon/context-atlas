package api_test

import (
	"testing"

	"example.com/kura/internal/api"
	"example.com/kura/internal/store/memstore"
)

func TestNew(t *testing.T) {
	if api.New(memstore.New()) == nil {
		t.Fatal("no server")
	}
}

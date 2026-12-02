// Package api is the HTTP API of kura.
package api

import (
	"net/http"

	"example.com/kura/internal/store"
	"example.com/kura/pkg/money"
	"example.com/ledger"
)

// Server answers requests about stock.
type Server struct {
	stock  store.Store
	ledger ledger.Book
}

// New returns a server over a store.
func New(stock store.Store) *Server { return &Server{stock: stock} }

// ServeHTTP answers one request.
func (s *Server) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte(money.Yen(s.stock.Value()).String()))
}

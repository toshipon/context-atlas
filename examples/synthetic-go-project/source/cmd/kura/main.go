// Command kura serves the stock-keeping API.
package main

import (
	"fmt"
	"os"

	"example.com/kura/internal/api"
	"example.com/kura/internal/config"
	"example.com/kura/internal/store"
)

func main() {
	settings := config.Load()
	server := api.New(store.New())
	fmt.Fprintln(os.Stderr, "listening on", settings.Address, server)
}

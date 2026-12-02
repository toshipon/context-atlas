// Package config reads the settings of kura from the environment.
package config

import "os"

// Settings are what kura is started with.
type Settings struct{ Address string }

// Load reads the settings.
func Load() Settings { return Settings{Address: os.Getenv("KURA_ADDRESS")} }

// What kura falls back on when the environment says nothing.
const (
	// The seconds a request may take.
	defaultRequestTimeout = 30
	maxRetries            = 3
	greeting              = "kura"
)

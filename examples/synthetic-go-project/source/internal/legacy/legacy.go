// Package legacy holds what the first version of kura did. Its import of the removed package
// is left as it was: it no longer builds.
package legacy

import (
	. "example.com/kura/pkg/money"

	_ "example.com/kura/internal/removed"
	_ "example.com/kura/internal/store"
)

// Price is a price as the first version wrote it.
var Price Yen

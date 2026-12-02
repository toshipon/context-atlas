// Package money holds amounts of money.
package money

import "strconv"

// Yen is an amount in yen.
type Yen int64

func (y Yen) String() string { return strconv.FormatInt(int64(y), 10) + " yen" }

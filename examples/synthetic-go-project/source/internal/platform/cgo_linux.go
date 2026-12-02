//go:build linux && cgo

// Package platform asks the system for what Go does not say.
package platform

// #include <unistd.h>
import "C"

// PageSize returns the size of a page of memory.
func PageSize() int { return int(C.getpagesize()) }

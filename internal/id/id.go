// Package id generates non-sequential, prefixed identifiers using crypto/rand.
package id

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// New returns a random prefixed identifier (e.g. "o-7f3a1b2c9d4e").
func New(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("id: crypto/rand failed: %v", err))
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

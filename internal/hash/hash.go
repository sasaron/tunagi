// Package hash makes the hashes that decide when to recreate.
package hash

import (
	"crypto/sha256"
	"encoding/hex"
)

// Of returns the SHA-256 of parts in hex. The separator keeps ("ab", "c") and ("a", "bc") apart.
func Of(parts ...string) string {
	sum := sha256.New()
	for _, part := range parts {
		sum.Write([]byte(part))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))
}

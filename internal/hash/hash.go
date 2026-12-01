package hash

import (
	"crypto/sha256"
	"encoding/hex"
)

// The separator keeps ("ab", "c") and ("a", "bc") apart.
func Of(parts ...string) string {
	sum := sha256.New()
	for _, part := range parts {
		sum.Write([]byte(part))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))
}

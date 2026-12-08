// Package units formats sizes.
package units

import "strconv"

// MiB rounds up, because container's sizes are given in whole mebibytes.
func MiB(bytes int64) string {
	const mib = 1 << 20
	return strconv.FormatInt((bytes+mib-1)/mib, 10) + "M"
}

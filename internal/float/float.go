// Package float converts numbers to float64.
package float

import (
	"strconv"
	"unsafe"

	"github.com/romshark/cldr/number"
)

// To64 returns x as a float64. For a float32, that is the float64 nearest
// to its shortest decimal, so that float32(0.1) is 0.1.
func To64[T number.Value](x T) float64 {
	// Only floats keep 1/2.
	var one T = 1
	if one/2 == 0 || unsafe.Sizeof(x) != 4 {
		return float64(x)
	}
	var buf [32]byte
	b := strconv.AppendFloat(buf[:0], float64(x), 'g', -1, 32)
	y, err := strconv.ParseFloat(unsafe.String(&b[0], len(b)), 64)
	if err != nil {
		return float64(x)
	}
	return y
}

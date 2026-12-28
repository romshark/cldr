package float

import (
	"math"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/number"
)

// TestTo64 ensures that [To64] converts a float32 by its shortest decimal
// and other numbers directly.
func TestTo64(t *testing.T) {
	type myFloat float32
	requireTo64(t, 0.1, float32(0.1))
	requireTo64(t, -1.15, myFloat(-1.15))
	requireTo64(t, 1e-45, float32(math.SmallestNonzeroFloat32))
	requireTo64(t, 3.4028235e38, float32(math.MaxFloat32))
	requireTo64(t, math.Inf(-1), float32(math.Inf(-1)))
	requireTo64(t, 0.1, 0.1)
	requireTo64(t, float64(float32(0.1)), float64(float32(0.1)))
	requireTo64(t, -3, int32(-3))
	requireTo64(t, math.MaxUint32, uint32(math.MaxUint32))
	test.RequireTrue(t, math.IsNaN(To64(float32(math.NaN()))))
	test.RequireTrue(t, math.Signbit(To64(float32(math.Copysign(0, -1)))))
}

// TestTo64Allocs ensures that [To64] doesn't allocate.
func TestTo64Allocs(t *testing.T) {
	x := float32(0.1)
	test.RequireEqual(t, 0.0, testing.AllocsPerRun(100, func() { _ = To64(x) }))
}

func requireTo64[T number.Value](t *testing.T, expect float64, x T) {
	t.Helper()
	test.RequireEqual(t, expect, To64(x), "%T %v", x, x)
}

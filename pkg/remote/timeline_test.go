package remote

import (
	"math"
	"testing"
)

func TestPlaceSegments(t *testing.T) {
	declared := []float64{0, 6, 12, 18, 24}
	for name, c := range map[string]struct {
		measured map[int]float64
		want     []float64
	}{
		"only the first":              {map[int]float64{0: 1.4}, []float64{1.4, 7.4, 13.4, 19.4, 25.4}},
		"drift is spread between":     {map[int]float64{0: 1.4, 4: 25.8}, []float64{1.4, 7.5, 13.6, 19.7, 25.8}},
		"a measured one stays put":    {map[int]float64{0: 0, 2: 12.4, 4: 24.4}, []float64{0, 6.2, 12.4, 18.4, 24.4}},
		"after the last measured one": {map[int]float64{0: 0, 1: 6.1}, []float64{0, 6.1, 12.1, 18.1, 24.1}},
		"another clock is left out":   {map[int]float64{0: 10, 3: 0, 4: 34}, []float64{10, 16, 22, 28, 34}},
	} {
		got := placeSegments(declared, c.measured)
		for i := range c.want {
			if math.Abs(got[i]-c.want[i]) > 1e-9 {
				t.Errorf("%s: %v, want %v", name, got, c.want)
				break
			}
		}
	}
}

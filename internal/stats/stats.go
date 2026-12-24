// Package stats holds the small set of robust statistics the product reports.
// Medians, quartiles and MAD are used because agent workloads are heavy-tailed:
// one runaway session must not define what "normal" means.
package stats

import (
	"math"
	"slices"
)

// Quantile interpolates linearly between order statistics (R type 7).
func Quantile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	position := q * float64(len(sorted)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	return sorted[lower] + (sorted[upper]-sorted[lower])*(position-float64(lower))
}

func Median(values []float64) float64 { return Quantile(values, 0.5) }

// Wilson returns the 95% Wilson score interval, which stays meaningful for the
// very small samples and extreme rates that benchmarks usually have.
func Wilson(successes, total int) (float64, float64) {
	if total <= 0 {
		return 0, 1
	}
	const z = 1.959963984540054
	n := float64(total)
	p := float64(successes) / n
	denominator := 1 + z*z/n
	center := (p + z*z/(2*n)) / denominator
	margin := z / denominator * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return math.Max(0, center-margin), math.Min(1, center+margin)
}

// RobustScore measures how far a value is from the median of its history in
// units comparable to standard deviations (0.6745·(x−median)/MAD).
func RobustScore(value float64, history []float64) (score, median float64) {
	median = Median(history)
	deviations := make([]float64, len(history))
	for i, item := range history {
		deviations[i] = math.Abs(item - median)
	}
	mad := Median(deviations)
	if mad == 0 {
		// A flat history has no spread; require a change relative to its level.
		mad = math.Max(math.Abs(median)*0.05, 1)
	}
	return 0.6745 * (value - median) / mad, median
}

package stats

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-3 }

func TestQuantiles(t *testing.T) {
	values := []float64{4, 1, 3, 2}
	if Median(values) != 2.5 || Quantile(values, 0.25) != 1.75 || Quantile(values, 1) != 4 {
		t.Fatalf("unexpected quantiles %v %v", Median(values), Quantile(values, 0.25))
	}
	if values[0] != 4 {
		t.Fatal("input was reordered")
	}
	if !math.IsNaN(Median(nil)) {
		t.Fatal("an empty sample has no median")
	}
}

// Reference values: Wilson 95% for 8/10 is [0.4902, 0.9433]; for 3/3 [0.4385, 1].
func TestWilsonReferenceValues(t *testing.T) {
	if low, high := Wilson(8, 10); !near(low, 0.4902) || !near(high, 0.9433) {
		t.Fatalf("8/10 gave [%f, %f]", low, high)
	}
	if low, high := Wilson(3, 3); !near(low, 0.4385) || high != 1 {
		t.Fatalf("3/3 gave [%f, %f]", low, high)
	}
}

func TestRobustScoreIgnoresPastOutliers(t *testing.T) {
	history := []float64{100, 110, 90, 105, 95, 100, 5000}
	if score, _ := RobustScore(1000, history); score < 10 {
		t.Fatalf("a tenfold jump scored only %f", score)
	}
	if score, _ := RobustScore(108, history); math.Abs(score) > 2 {
		t.Fatalf("an ordinary day scored %f", score)
	}
	if score, _ := RobustScore(100, []float64{100, 100, 100}); score != 0 {
		t.Fatalf("a flat history scored %f", score)
	}
}

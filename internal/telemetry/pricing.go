package telemetry

import (
	"errors"
	"math"
)

type Rate struct {
	InputPerMillion      *int64
	OutputPerMillion     *int64
	CacheReadPerMillion  *int64
	CacheWritePerMillion *int64
	ReasoningPerMillion  *int64
}

// CostMicros calculates API-equivalent cost without floating point arithmetic.
// Reasoning is charged separately only when a distinct rate is supplied;
// otherwise it is assumed to be included in output tokens by the source.
func CostMicros(event Event, rate Rate) (*int64, error) {
	components := []struct {
		count *int64
		rate  *int64
	}{
		{event.InputTokens, rate.InputPerMillion},
		{event.OutputTokens, rate.OutputPerMillion},
		{event.CacheReadTokens, rate.CacheReadPerMillion},
		{event.CacheWriteTokens, rate.CacheWritePerMillion},
	}
	if rate.ReasoningPerMillion != nil {
		components = append(components, struct {
			count *int64
			rate  *int64
		}{event.ReasoningTokens, rate.ReasoningPerMillion})
	}
	var total int64
	observed := false
	for _, component := range components {
		if component.count == nil {
			continue
		}
		observed = true
		if component.rate == nil {
			return nil, errors.New("price unavailable for an observed token category")
		}
		part, err := multiplyDivide(*component.count, *component.rate, 1_000_000)
		if err != nil {
			return nil, err
		}
		if total > math.MaxInt64-part {
			return nil, errors.New("cost overflow")
		}
		total += part
	}
	if !observed {
		return nil, nil
	}
	return &total, nil
}

func multiplyDivide(value, rate, divisor int64) (int64, error) {
	if value < 0 || rate < 0 || divisor <= 0 {
		return 0, errors.New("invalid cost input")
	}
	// Splitting the token count avoids overflowing value*rate for realistic rates.
	whole := value / divisor
	remainder := value % divisor
	if rate != 0 && whole > math.MaxInt64/rate {
		return 0, errors.New("cost overflow")
	}
	if remainder != 0 && rate > math.MaxInt64/remainder {
		return 0, errors.New("cost overflow")
	}
	return whole*rate + remainder*rate/divisor, nil
}

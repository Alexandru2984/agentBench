package telemetry

import "testing"

func TestCostMicros(t *testing.T) {
	event := validEvent()
	event.InputTokens = i64(2_000_000)
	event.OutputTokens = i64(500_000)
	event.CacheReadTokens = i64(1_000_000)
	event.CacheWriteTokens = i64(250_000)
	event.ReasoningTokens = i64(100_000)
	rate := Rate{InputPerMillion: i64(3_000_000), OutputPerMillion: i64(15_000_000), CacheReadPerMillion: i64(300_000), CacheWritePerMillion: i64(3_750_000)}
	cost, err := CostMicros(event, rate)
	if err != nil {
		t.Fatal(err)
	}
	// $6 + $7.50 + $0.30 + $0.9375 = $14.7375. Reasoning is already output.
	if *cost != 14_737_500 {
		t.Fatalf("cost = %d", *cost)
	}
}

func TestCostMissingPriceAndLargeValues(t *testing.T) {
	event := validEvent()
	event.InputTokens = i64(9_000_000_000_000)
	if _, err := CostMicros(event, Rate{}); err == nil {
		t.Fatal("missing price must not be free")
	}
	cost, err := CostMicros(event, Rate{InputPerMillion: i64(1_000_000)})
	if err != nil || *cost != 9_000_000_000_000 {
		t.Fatalf("large cost = %v, %v", cost, err)
	}
}

func TestCostSeparateReasoningRate(t *testing.T) {
	event := validEvent()
	event.ReasoningTokens = i64(1_000_000)
	cost, err := CostMicros(event, Rate{ReasoningPerMillion: i64(2_000_000)})
	if err != nil || *cost != 2_000_000 {
		t.Fatalf("reasoning cost = %v, %v", cost, err)
	}
}

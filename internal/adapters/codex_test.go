package adapters

import (
	"strings"
	"testing"
	"time"
)

func TestParseCodexJSONL(t *testing.T) {
	input := `{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"SYNTHETIC_PRIVATE_COMMAND","status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"SYNTHETIC_PRIVATE_COMMAND","status":"completed","exit_code":0}}
{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"SYNTHETIC_PRIVATE_RESPONSE"}}
{"type":"turn.completed","usage":{"input_tokens":24763,"cached_input_tokens":24448,"output_tokens":122,"reasoning_output_tokens":20}}`
	events, err := ParseCodexJSONL(strings.NewReader(input), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %d", len(events))
	}
	usage := events[1]
	if *usage.InputTokens != 315 || *usage.CacheReadTokens != 24448 || *usage.TotalTokens() != 24885 {
		t.Fatalf("token normalization = %+v", usage)
	}
	for _, event := range events {
		if strings.Contains(event.ToolCategory, "PRIVATE") || event.Attributes != nil {
			t.Fatal("sensitive content survived")
		}
	}
}

func TestCodexRejectsInvalidTokenInclusion(t *testing.T) {
	input := `{"type":"thread.started","thread_id":"synthetic"}
{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":2,"output_tokens":0,"reasoning_output_tokens":0}}`
	if _, err := ParseCodexJSONL(strings.NewReader(input), time.Now()); err == nil {
		t.Fatal("cached tokens greater than input accepted")
	}
}

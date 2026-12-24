package api

import "testing"

func TestJUnitSummaryAndUnsafeXML(t *testing.T) {
	body := []byte(`<testsuite tests="4" failures="1" errors="0" skipped="1"><testcase classname="synthetic" name="SYNTHETIC_PRIVATE_TEST_NAME"/></testsuite>`)
	total, passed, failed, skipped, err := parseJUnit(body)
	if err != nil || *total != 4 || *passed != 2 || *failed != 1 || *skipped != 1 {
		t.Fatalf("unexpected JUnit summary: %v %v %v %v %v", total, passed, failed, skipped, err)
	}
	unsafe := []byte(`<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><testsuite tests="1" failures="0" errors="0" skipped="0"><testcase name="&xxe;"/></testsuite>`)
	if _, _, _, _, err := parseJUnit(unsafe); err == nil {
		t.Fatal("unsafe XML entity accepted")
	}
}

func TestLCOVAndSARIF(t *testing.T) {
	lines, hit, coverage, err := parseLCOV([]byte("SF:SYNTHETIC_PRIVATE_PATH\nDA:1,1\nLF:10\nLH:8\nend_of_record\n"))
	if err != nil || *lines != 10 || *hit != 8 || *coverage != 8000 {
		t.Fatalf("unexpected coverage: %v %v %v %v", lines, hit, coverage, err)
	}
	findings, err := parseSARIF([]byte(`{"runs":[{"results":[{"message":{"text":"SYNTHETIC_PRIVATE_DIAGNOSTIC"}}]}]}`))
	if err != nil || *findings != 1 {
		t.Fatalf("unexpected SARIF summary: %v %v", findings, err)
	}
}

func TestQualityParsersRejectImpossibleSummaries(t *testing.T) {
	if _, _, _, err := parseLCOV([]byte("LF:-5\nLH:1\n")); err == nil {
		t.Fatal("negative LCOV counters were accepted")
	}
	if _, err := parseSARIF([]byte(`{"runs":[]}`)); err == nil {
		t.Fatal("SARIF without runs was accepted")
	}
}

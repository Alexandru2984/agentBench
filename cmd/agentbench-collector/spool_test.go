package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestSpoolBoundAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spool.jsonl")
	buffer, err := openSpool(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"one", "two", "three"} {
		body, _ := json.Marshal(map[string]string{"id": value})
		buffer.add(envelope{Path: "/ingest", Body: body, Count: 1})
	}
	if buffer.len() != 2 {
		t.Fatalf("spool length = %d", buffer.len())
	}
	recovered, err := openSpool(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.len() != 2 || !json.Valid(recovered.first().Body) {
		t.Fatal("valid bounded spool not recovered")
	}
	recovered.removeFirst()
	if recovered.len() != 1 {
		t.Fatal("delivery did not remove envelope")
	}
}

package secretbox

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestSealBindsPurposeAndDetectsTampering(t *testing.T) {
	box, err := New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("synthetic", "totp:user-1")
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := box.Open(sealed, "totp:user-1"); err != nil || opened != "synthetic" {
		t.Fatalf("round trip failed: %q %v", opened, err)
	}
	if _, err := box.Open(sealed, "totp:user-2"); err == nil {
		t.Fatal("ciphertext opened for another owner")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := box.Open(sealed, "totp:user-1"); err == nil {
		t.Fatal("tampered ciphertext opened")
	}
}

func TestMissingAndInvalidKeys(t *testing.T) {
	box, err := New("")
	if err != nil || box.Available() {
		t.Fatal("an empty key must disable encryption")
	}
	if _, err := box.Seal("x", "y"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unexpected error %v", err)
	}
	if _, err := New("c2hvcnQ="); err == nil {
		t.Fatal("a short key was accepted")
	}
}

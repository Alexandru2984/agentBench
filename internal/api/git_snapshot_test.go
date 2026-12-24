package api

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGitSnapshotIgnoresRepositoryHelpers(t *testing.T) {
	repository := t.TempDir()
	marker := filepath.Join(t.TempDir(), "executed")
	helper := filepath.Join(t.TempDir(), "helper.sh")
	script := "#!/bin/sh\ncat >/dev/null\necho '-----BEGIN PGP SIGNATURE-----'\necho 'synthetic'\necho '-----END PGP SIGNATURE-----'\necho '[GNUPG:] SIG_CREATED ' >&2\ntouch '" + marker + "'\n"
	if err := os.WriteFile(helper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("git", append([]string{"-C", repository, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.test"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, output)
		}
	}
	git("init", "-q")
	git("config", "gpg.program", helper)
	git("config", "log.showSignature", "true")
	if err := os.WriteFile(filepath.Join(repository, "file.txt"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-S", "-m", "signed")
	if err := os.Remove(marker); err != nil {
		t.Fatalf("fixture did not sign through the helper: %v", err)
	}
	stats, err := collectGitStats(context.Background(), repository, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil || stats.Commits != 1 || stats.LinesAdded != 1 {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repository configuration executed a helper program")
	}
}

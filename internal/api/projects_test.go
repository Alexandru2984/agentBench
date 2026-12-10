package api

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestCollectGitStatsDoesNotNeedCommitMessages(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	repository := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", repository}, args...)...)
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.test", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.test")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git fixture: %v: %s", err, output)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(repository, "fixture.txt"), []byte("first\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "fixture.txt")
	run("commit", "-q", "-m", "SYNTHETIC_PRIVATE_COMMIT_MESSAGE")
	from := time.Now().Add(-time.Hour)
	to := time.Now().Add(time.Hour)
	stats, err := collectGitStats(context.Background(), repository, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Commits != 1 || stats.Files != 1 || stats.LinesAdded != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

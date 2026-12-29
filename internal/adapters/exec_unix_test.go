//go:build unix

package adapters

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// script writes an executable that stands in for OpenCode.
func script(t *testing.T, body string) ExecRunner {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return ExecRunner{Binary: path}
}

func waitForPID(t *testing.T, path string) int {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		content, _ := os.ReadFile(path)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(content))); err == nil {
			return pid
		}
	}
	t.Fatal("the child process did not start")
	return 0
}

func expectGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		// A killed orphan can stay a zombie until init collects it.
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) || err == nil && strings.Contains(string(stat), ") Z ") {
			return
		}
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Errorf("child process %d is still running", pid)
}

func TestCancellationStopsOpenCodeAndItsChildren(t *testing.T) {
	child := filepath.Join(t.TempDir(), "child")
	runner := script(t, "sleep 300 &\necho $! > "+child+"\nwait")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := runner.Run(ctx, "stats")
		done <- err
	}()
	pid := waitForPID(t, child)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a cancelled command reported success")
		}
	case <-time.After(10 * time.Second):
		t.Error("Run did not return after cancellation")
	}
	expectGone(t, pid)
}

// The child inherits the output pipe. Waiting for it would block the collector for as long as it lives.
func TestChildLeftBehindNeitherBlocksNorSurvives(t *testing.T) {
	for name, exit := range map[string]string{"success": "echo '{}'\nexit 0", "failure": "exit 1"} {
		t.Run(name, func(t *testing.T) {
			child := filepath.Join(t.TempDir(), "child")
			started := time.Now()
			_, err := script(t, "sleep 300 &\necho $! > "+child+"\n"+exit).Run(context.Background(), "api")
			if (err == nil) != (name == "success") {
				t.Errorf("error = %v", err)
			}
			if elapsed := time.Since(started); elapsed > 10*time.Second {
				t.Errorf("Run took %v", elapsed)
			}
			expectGone(t, waitForPID(t, child))
		})
	}
}

func TestConcurrentCommandsDoNotStopEachOther(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	survivor := script(t, "while [ ! -e "+gate+" ]; do sleep 0.02; done\necho finished")
	result := make(chan string, 1)
	go func() {
		output, err := survivor.Run(context.Background(), "stats")
		if err != nil {
			output = []byte(err.Error())
		}
		result <- strings.TrimSpace(string(output))
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := script(t, "sleep 300").Run(ctx, "api"); err == nil {
		t.Error("the timed out command reported success")
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := <-result; got != "finished" {
		t.Errorf("the other command returned %q", got)
	}
}

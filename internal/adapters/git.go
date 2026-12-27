package adapters

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func RegisteredRepository(input string, allowedRoots []string) (string, error) {
	if !filepath.IsAbs(input) || strings.ContainsRune(input, '\x00') || strings.HasPrefix(input, "-") {
		return "", errors.New("absolute path required")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(input))
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(resolved, "-") {
		return "", errors.New("invalid path")
	}
	// Standalone installations can omit an allowlist. The privileged local
	// telemetry collector always requires explicitly configured roots.
	if len(allowedRoots) == 0 {
		allowedRoots = []string{filepath.VolumeName(resolved) + string(filepath.Separator)}
	}
	for _, root := range allowedRoots {
		if !filepath.IsAbs(root) {
			continue
		}
		resolvedRoot, err := filepath.EvalSymlinks(filepath.Clean(root))
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(resolvedRoot, resolved)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		// Root.Stat enforces confinement even if a path component is replaced
		// with a symlink between canonicalization and the metadata lookup.
		scope, err := os.OpenRoot(resolvedRoot)
		if err != nil {
			continue
		}
		info, statErr := scope.Stat(rel)
		_, gitErr := scope.Stat(filepath.Join(rel, ".git"))
		_ = scope.Close()
		if statErr == nil && info.IsDir() && gitErr == nil {
			return resolved, nil
		}
	}
	return "", errors.New("repository is not a Git work tree within allowed roots")
}

type GitStats struct {
	Commits, Files           int
	LinesAdded, LinesRemoved int64
}

func CollectGitStats(ctx context.Context, repository string, from, to time.Time) (GitStats, error) {
	var stats GitStats
	if strings.HasPrefix(repository, "-") || !filepath.IsAbs(repository) {
		return stats, errors.New("invalid repository path")
	}
	// Repository-local configuration is untrusted. Every setting that can start a
	// helper program (pager, diff drivers, signature checks, fsmonitor, transport)
	// is overridden on the command line, which has the highest precedence.
	command := exec.CommandContext(ctx, "git", "-c", "core.pager=cat", "-c", "diff.external=", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "safe.bareRepository=explicit", "-c", "log.showSignature=false", "-c", "gpg.program=/bin/false", "-c", "gpg.ssh.program=/bin/false", "-c", "gpg.x509.program=/bin/false", "-c", "core.sshCommand=/bin/false", "-C", repository, "log", "--no-show-signature", "--no-ext-diff", "--no-textconv", "--max-count=10000", "--since="+from.UTC().Format(time.RFC3339), "--until="+to.UTC().Format(time.RFC3339), "--format=@COMMIT@%H", "--numstat")
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
	output := &cappedBuffer{limit: 8 << 20}
	command.Stdout = output
	if err := command.Run(); err != nil {
		if output.exceeded {
			return stats, errors.New("Git output exceeds safety limit")
		}
		return stats, errors.New("read-only Git log failed")
	}
	scanner := bufio.NewScanner(&output.Buffer)
	scanner.Buffer(make([]byte, 4096), 128<<10)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "@COMMIT@") {
			stats.Commits++
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		added, err1 := strconv.ParseInt(parts[0], 10, 64)
		removed, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 == nil && err2 == nil {
			stats.Files++
			stats.LinesAdded += added
			stats.LinesRemoved += removed
		}
	}
	return stats, scanner.Err()
}

type cappedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}

// Package worktree detects git worktrees and names them.
package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os/exec"
	"path/filepath"
	"strings"
)

func git(ctx context.Context, dir string, args ...string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output() //nolint:gosec // G204: the callers below pass fixed git arguments
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n"), nil
}

func Root(ctx context.Context, dir string) (string, bool) {
	lines, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil || len(lines) != 1 {
		return "", false
	}
	return lines[0], true
}

// Name returns a name for the linked worktree holding dir, or "" outside one. The branch names
// the worktree because git never checks out one branch in two worktrees.
func Name(ctx context.Context, dir string) string {
	lines, err := git(ctx, dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
	if err != nil || len(lines) != 3 || filepath.Clean(lines[1]) == filepath.Clean(lines[2]) {
		return ""
	}
	if branch, err := git(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && len(branch) == 1 && branch[0] != "HEAD" {
		return branch[0]
	}
	sum := sha256.Sum256([]byte(lines[0]))
	return filepath.Base(lines[0]) + "-" + hex.EncodeToString(sum[:])[:6]
}

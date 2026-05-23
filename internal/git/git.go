// Package git wraps the git CLI for the operations ccpm needs.
package git

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Status is a parsed snapshot of a repo's git state.
type Status struct {
	Branch    string
	Clean     bool
	Ahead     int
	Behind    int
	Staged    int
	Unstaged  int
	Untracked int
	Err       error // non-nil if status couldn't be read
}

// run executes a git command in dir and returns trimmed stdout.
func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("git %s: %w: %s",
			strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// GetStatus reads and parses the git status for a repo.
func GetStatus(dir string) Status {
	s := Status{}

	// Branch name
	branch, err := run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		s.Err = err
		return s
	}
	s.Branch = branch

	// Porcelain v2 with branch header gives us ahead/behind + file states
	out, err := run(dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		s.Err = err
		return s
	}

	lines := strings.Split(out, "\n")
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "# branch.ab "):
			// "# branch.ab +A -B"
			parts := strings.Fields(line)
			if len(parts) >= 4 {
				s.Ahead = atoiSigned(parts[2])
				s.Behind = atoiSigned(parts[3])
			}
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "):
			// Changed/renamed entry: field 2 is XY status code
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				xy := fields[1]
				if len(xy) == 2 {
					if xy[0] != '.' {
						s.Staged++
					}
					if xy[1] != '.' {
						s.Unstaged++
					}
				}
			}
		case strings.HasPrefix(line, "? "):
			s.Untracked++
		}
	}

	s.Clean = s.Staged == 0 && s.Unstaged == 0 && s.Untracked == 0
	return s
}

// atoiSigned parses "+3" or "-2" into an int (absolute value).
func atoiSigned(s string) int {
	s = strings.TrimPrefix(s, "+")
	s = strings.TrimPrefix(s, "-")
	n, _ := strconv.Atoi(s)
	return n
}

// Pull runs git pull (fast-forward only to avoid surprise merge commits).
func Pull(dir string) (string, error) {
	return run(dir, "pull", "--ff-only")
}

// Push runs git push.
func Push(dir string) (string, error) {
	return run(dir, "push")
}

// PushTags pushes tags.
func PushTags(dir string) (string, error) {
	return run(dir, "push", "--tags")
}

// AddAll stages all changes.
func AddAll(dir string) (string, error) {
	return run(dir, "add", "-A")
}

// Commit creates a commit with the given message. Returns error if nothing to commit.
func Commit(dir, message string) (string, error) {
	return run(dir, "commit", "-m", message)
}

// HasStagedChanges reports whether there is anything staged to commit.
func HasStagedChanges(dir string) bool {
	// diff --cached --quiet exits 1 if there ARE staged changes
	cmd := exec.Command("git", "diff", "--cached", "--quiet")
	cmd.Dir = dir
	return cmd.Run() != nil
}

// Tag creates an annotated tag.
func Tag(dir, tag, message string) (string, error) {
	return run(dir, "tag", "-a", tag, "-m", message)
}

// TagExists reports whether a tag already exists locally.
func TagExists(dir, tag string) bool {
	out, err := run(dir, "tag", "--list", tag)
	return err == nil && out == tag
}

// ShortLog returns the last n commit subjects.
func ShortLog(dir string, n int) (string, error) {
	return run(dir, "log", fmt.Sprintf("-%d", n), "--oneline")
}

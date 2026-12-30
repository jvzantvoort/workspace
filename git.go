package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// gitEnv returns the environment without the variables that point git to
// another repository, which are set when called from a git hook or alias
func gitEnv() []string {
	var env []string
	for _, item := range os.Environ() {
		switch key, _, _ := strings.Cut(item, "="); key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_COMMON_DIR":
		default:
			env = append(env, item)
		}
	}
	return env
}

// git runs git in dir and returns its output. Progress and errors are also
// written to stderr if that is not nil.
func git(ctx context.Context, dir string, stderr io.Writer, args ...string) (string, error) {
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if stderr != nil {
		cmd.Stderr = io.MultiWriter(stderr, &errOut)
	}
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errOut.String()); msg != "" && stderr == nil {
			err = fmt.Errorf("%w: %s", err, msg)
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return out.String(), nil
}

func validateURL(url string) error {
	if url == "" || strings.HasPrefix(url, "-") {
		return fmt.Errorf("invalid repository url %q", url)
	}
	return nil
}

func gitClone(ctx context.Context, stderr io.Writer, url, branch, dest string) error {
	if err := validateURL(url); err != nil {
		return err
	}
	args := []string{"clone"}
	if branch != "" {
		args = append(args, "--branch="+branch)
	}
	_, err := git(ctx, "", stderr, append(args, "--", url, dest)...)
	return err
}

// RepoStatus is the state of a repository in a workspace
type RepoStatus struct {
	Repo
	Missing  bool
	Branch   string // checked out branch, empty if detached
	Upstream string // empty if the branch has none
	Dirty    bool   // has uncommitted or untracked files
	Ahead    int    // as of the last fetch
	Behind   int
	Err      error // why the status could not be determined
}

func repoStatus(ctx context.Context, root string, repo Repo) RepoStatus {
	status := RepoStatus{Repo: repo}
	dir := filepath.Join(root, repo.Path)

	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		status.Missing = true
		return status
	}
	// without this check git would use the repository of a parent directory
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		status.Err = errors.New("not a git repository")
		return status
	}
	out, err := git(ctx, dir, nil, "status", "--porcelain=v2", "--branch")
	if err != nil {
		status.Err = err
		return status
	}
	status.parse(out)
	return status
}

// parse reads the output of git status --porcelain=v2 --branch
func (s *RepoStatus) parse(out string) {
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		header, ok := strings.CutPrefix(line, "# ")
		if !ok {
			s.Dirty = s.Dirty || line != ""
			continue
		}
		key, value, _ := strings.Cut(header, " ")
		switch key {
		case "branch.head":
			if value != "(detached)" {
				s.Branch = value
			}
		case "branch.upstream":
			s.Upstream = value
		case "branch.ab":
			ahead, behind, _ := strings.Cut(value, " ")
			s.Ahead, _ = strconv.Atoi(strings.TrimPrefix(ahead, "+"))
			s.Behind, _ = strconv.Atoi(strings.TrimPrefix(behind, "-"))
		}
	}
}

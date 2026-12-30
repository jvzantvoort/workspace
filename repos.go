package workspace

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Repo is a line of .workspace/repos.lst
type Repo struct {
	Path   string // location in the workspace
	URL    string
	Branch string // empty for the default branch
}

func (r Repo) validate() error {
	path := filepath.Clean(r.Path)
	if r.Path == "" || path == "." || !filepath.IsLocal(path) {
		return fmt.Errorf("invalid path %q: must be below the workspace", r.Path)
	}
	if first, _, _ := strings.Cut(filepath.ToSlash(path), "/"); first == MetaDirName {
		return fmt.Errorf("invalid path %q: %s is reserved", r.Path, MetaDirName)
	}
	return validateURL(r.URL)
}

// ParseRepos reads lines formatted as "path;url[;branch]". Empty lines and
// lines starting with "#" are ignored.
func ParseRepos(r io.Reader) ([]Repo, error) {
	var repos []Repo
	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	for lineno := 1; scanner.Scan(); lineno++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) < 2 || len(fields) > 3 {
			return nil, fmt.Errorf("line %d: expected path;url[;branch]", lineno)
		}
		repo := Repo{Path: strings.TrimSpace(fields[0]), URL: strings.TrimSpace(fields[1])}
		if len(fields) == 3 {
			repo.Branch = strings.TrimSpace(fields[2])
		}
		if err := repo.validate(); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineno, err)
		}
		repo.Path = filepath.Clean(repo.Path)
		if seen[repo.Path] {
			return nil, fmt.Errorf("line %d: duplicate path %q", lineno, repo.Path)
		}
		seen[repo.Path] = true
		repos = append(repos, repo)
	}
	return repos, scanner.Err()
}

// Repos returns the repositories listed in .workspace/repos.lst
func (w Workspace) Repos() ([]Repo, error) {
	path := w.MetaPath("repos.lst")
	fh, err := os.Open(path) // #nosec G304 - path of a registered workspace
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	repos, err := ParseRepos(fh)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return repos, nil
}

// Action tells what Update did with a repository
type Action string

// The possible values of Action
const (
	ActionCloned   Action = "cloned"
	ActionUpdated  Action = "updated"
	ActionUpToDate Action = "up to date"
	ActionSkipped  Action = "skipped"
	ActionFailed   Action = "failed"
)

// RepoResult is the result of updating a repository
type RepoResult struct {
	Repo
	Action Action
	Reason string // why it was skipped or failed
}

func (m *Manager) updateRepo(ctx context.Context, ws Workspace, repo Repo) RepoResult {
	result := func(action Action, reason string) RepoResult {
		return RepoResult{Repo: repo, Action: action, Reason: reason}
	}
	dir := filepath.Join(ws.Dir, repo.Path)

	status := repoStatus(ctx, ws.Dir, repo)
	if status.Missing {
		if err := gitClone(ctx, m.Stderr, repo.URL, repo.Branch, dir); err != nil {
			return result(ActionFailed, err.Error())
		}
		return result(ActionCloned, "")
	}
	if status.Err != nil {
		return result(ActionFailed, status.Err.Error())
	}
	if _, err := git(ctx, dir, nil, "fetch"); err != nil {
		return result(ActionFailed, err.Error())
	}
	status = repoStatus(ctx, ws.Dir, repo)
	switch {
	case status.Err != nil:
		return result(ActionFailed, status.Err.Error())
	case status.Branch == "":
		return result(ActionSkipped, "detached HEAD")
	case status.Upstream == "":
		return result(ActionSkipped, "branch "+status.Branch+" has no upstream")
	case status.Dirty:
		return result(ActionSkipped, "dirty")
	case status.Ahead > 0 && status.Behind > 0:
		return result(ActionSkipped, "diverged from "+status.Upstream)
	case status.Behind == 0:
		return result(ActionUpToDate, "")
	}
	if _, err := git(ctx, dir, nil, "merge", "--ff-only", "@{upstream}"); err != nil {
		return result(ActionFailed, err.Error())
	}
	return result(ActionUpdated, "")
}

// syncRepos clones or updates all repositories. A failure does not stop the
// others from being handled.
func (m *Manager) syncRepos(ctx context.Context, ws Workspace) ([]RepoResult, error) {
	repos, err := ws.Repos()
	if err != nil {
		return nil, err
	}
	var results []RepoResult
	var errs []error
	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		result := m.updateRepo(ctx, ws, repo)
		if result.Action == ActionFailed {
			errs = append(errs, fmt.Errorf("%s: %s", repo.Path, result.Reason))
		}
		results = append(results, result)
	}
	return results, errors.Join(errs...)
}

// Update clones missing repositories, fast-forwards the others and executes
// the update tasks. The tasks are not executed if a repository failed.
func (m *Manager) Update(ctx context.Context, ws Workspace) ([]RepoResult, error) {
	if err := ws.Check(); err != nil {
		return nil, err
	}
	results, err := m.syncRepos(ctx, ws)
	if err != nil {
		return results, err
	}
	return results, m.runTasks(ctx, ws, TaskUpdate)
}

// Status returns the state of the repositories. It does not contact the
// remotes, so ahead and behind are as of the last fetch.
func (m *Manager) Status(ctx context.Context, ws Workspace) ([]RepoStatus, error) {
	if err := ws.Check(); err != nil {
		return nil, err
	}
	repos, err := ws.Repos()
	if err != nil {
		return nil, err
	}
	statuses := make([]RepoStatus, 0, len(repos))
	for _, repo := range repos {
		statuses = append(statuses, repoStatus(ctx, ws.Dir, repo))
	}
	return statuses, ctx.Err()
}

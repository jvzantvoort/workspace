package workspace

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// testManager returns a Manager in a temporary home directory
func testManager(t *testing.T) (*Manager, string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir()) // a symlink on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv(EnvName, "")
	t.Setenv(EnvDir, "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.com")
	}
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	m.Version = "1.2.3"
	m.Stdin, m.Stdout, m.Stderr = nil, io.Discard, io.Discard
	return m, home
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), mode))
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(context.Background(), dir, nil, args...)
	must(t, err)
	return out
}

// commit writes a file in a repository and commits it
func commit(t *testing.T, dir, name, content string) {
	t.Helper()
	write(t, filepath.Join(dir, name), content, 0o644)
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "change "+name)
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	commit(t, dir, "README", "one")
	return dir
}

// addTemplate writes the files of a template. Tasks are executable.
func addTemplate(t *testing.T, m *Manager, name string, files map[string]string) {
	t.Helper()
	for file, content := range files {
		mode := os.FileMode(0o644)
		if strings.Contains(file, "/tasks/") {
			mode = 0o755
		}
		write(t, filepath.Join(m.TemplateDir, name, file), content, mode)
	}
}

func TestValidateName(t *testing.T) {
	for _, name := range []string{"a", "_a", "Project-1.2_x"} {
		if err := ValidateName(name); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{"", ".", "..", ".a", "-a", "a/b", "a b", "a\n", "é"} {
		if ValidateName(name) == nil {
			t.Errorf("ValidateName(%q) expected an error", name)
		}
	}
}

func TestParseRepos(t *testing.T) {
	repos, err := ParseRepos(strings.NewReader("# comment\n\nwork/a;git@example.com:a.git\nb/;https://example.com/b;dev\n"))
	must(t, err)
	want := []Repo{{"work/a", "git@example.com:a.git", ""}, {"b", "https://example.com/b", "dev"}}
	if !slices.Equal(repos, want) {
		t.Errorf("got %v, want %v", repos, want)
	}
	for _, line := range []string{
		"a", "a;", ";url", "a;b;c;d", "../a;url", "/a;url", ".;url", ".workspace/x;url",
		"x/../.workspace;url", "a;--upload-pack=x", "a;url\na/;url",
	} {
		if _, err := ParseRepos(strings.NewReader(line)); err == nil {
			t.Errorf("ParseRepos(%q) expected an error", line)
		}
	}
}

func TestSetup(t *testing.T) {
	m, home := testManager(t)
	config := filepath.Join(m.TemplateDir, "default", "workspace.yaml")
	want := []string{m.RegistryDir, m.TemplateDir, filepath.Dir(config), config, filepath.Join(home, "Workspace")}
	for _, created := range []bool{true, false} {
		paths, err := m.Setup()
		must(t, err)
		if len(paths) != len(want) {
			t.Fatalf("Setup() = %v, want %v", paths, want)
		}
		for i, path := range paths {
			if path != (SetupPath{want[i], created}) || !exists(path.Path) {
				t.Errorf("got %+v, want %s, created %v", path, want[i], created)
			}
		}
	}
	tmpl, err := m.Template(DefaultTemplate)
	must(t, err)
	if tmpl.Source != filepath.Dir(config) {
		t.Errorf("Source = %q", tmpl.Source)
	}
	_, err = m.Create(context.Background(), CreateOptions{Name: "one"})
	must(t, err)
}

func TestSetupKeepsTemplate(t *testing.T) {
	m, home := testManager(t)
	content := "base_dir: ~/elsewhere\n"
	addTemplate(t, m, "default", map[string]string{"workspace.yaml": content})
	_, err := m.Setup()
	must(t, err)
	if got := read(t, filepath.Join(m.TemplateDir, "default/workspace.yaml")); got != content {
		t.Errorf("template is changed to %q", got)
	}
	if !exists(filepath.Join(home, "elsewhere")) || exists(filepath.Join(home, "Workspace")) {
		t.Error("base_dir of the existing template is not used")
	}
}

func TestSetupNotADirectory(t *testing.T) {
	m, _ := testManager(t)
	write(t, m.RegistryDir, "", 0o644)
	if _, err := m.Setup(); err == nil {
		t.Error("expected an error")
	}
}

func TestCreateDefault(t *testing.T) {
	m, home := testManager(t)
	ws, err := m.Create(context.Background(), CreateOptions{Name: "one", Description: "First: one"})
	must(t, err)
	if want := filepath.Join(home, "Workspace", "one"); ws.Dir != want {
		t.Errorf("Dir = %s, want %s", ws.Dir, want)
	}
	if got := read(t, filepath.Join(home, ".local/state/workspace/one")); got != ws.Dir+"\n" {
		t.Errorf("registration = %q", got)
	}
	for _, name := range []string{
		"bin/activate", "config.yaml", "repos.lst", "bash.env", "zsh.env",
		"tasks/destroy", "tasks/backup", "tasks/setup", "tasks/update",
	} {
		if !exists(ws.MetaPath(name)) {
			t.Errorf("%s is missing", name)
		}
	}
	cfg, err := ws.Config()
	must(t, err)
	if cfg.Name != "one" || cfg.Description != "First: one" || cfg.Template != "default" ||
		cfg.Version.Workspace != "1.2.3" || cfg.Version.Template != "1.0.0" {
		t.Errorf("config = %+v", cfg)
	}
	if _, err := m.Create(context.Background(), CreateOptions{Name: "one", Destination: t.TempDir()}); !errors.Is(err, ErrExists) {
		t.Errorf("second create: %v", err)
	}
	if _, err := m.Create(context.Background(), CreateOptions{Name: "two", Destination: ws.Dir}); err == nil {
		t.Error("create in a directory that is not empty expected an error")
	}
}

func TestCreateFromTemplate(t *testing.T) {
	m, home := testManager(t)
	repo := newRepo(t)
	addTemplate(t, m, "full", map[string]string{
		"workspace.yaml": "version: 2.0.0\nbase_dir: ~/elsewhere\nvariables:\n" +
			"  - {name: author, description: Who, default: me}\n  - {name: flag, default: true}\n",
		"docs/info.txt.gtmpl":             "{{ .author }} {{ .flag }} {{ .workspace_name }}",
		"plain.txt":                       "{{ .author }}",
		".workspace/repos.lst.gtmpl":      "src/repo;" + repo + "\n",
		".workspace/config.yaml":          "name: evil\n",
		".workspace/tasks/setup/20-two":   "#!/bin/sh\necho \"two $WORKSPACE\" >> order\n",
		".workspace/tasks/setup/10-one":   "#!/bin/sh\ntest -f src/repo/README && echo \"one $WSDIR\" >> order\n",
		".workspace/tasks/update/10-task": "#!/bin/sh\ntouch updated\n",
	})
	write(t, filepath.Join(m.TemplateDir, "full/.workspace/tasks/setup/README"), "not executable", 0o644)

	ws, err := m.Create(context.Background(), CreateOptions{
		Name: "x", Template: "full",
		Ask: func(v Variable) (string, error) {
			if v.Name == "author" {
				return "you", nil
			}
			return v.Default, nil
		},
	})
	must(t, err)
	if want := filepath.Join(home, "elsewhere", "x"); ws.Dir != want {
		t.Errorf("Dir = %s, want %s", ws.Dir, want)
	}
	for name, want := range map[string]string{
		"docs/info.txt": "you true x",
		"plain.txt":     "{{ .author }}",
		"order":         "one " + ws.Dir + "\ntwo x\n",
	} {
		if got := read(t, filepath.Join(ws.Dir, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if exists(filepath.Join(ws.Dir, "workspace.yaml")) {
		t.Error("workspace.yaml should not be copied")
	}
	cfg, err := ws.Config()
	must(t, err)
	if cfg.Name != "x" || cfg.Answers["author"] != "you" || cfg.Answers["flag"] != "true" {
		t.Errorf("config = %+v", cfg)
	}
	if _, err = m.Update(context.Background(), ws); err != nil || !exists(filepath.Join(ws.Dir, "updated")) {
		t.Errorf("update task not executed: %v", err)
	}
}

func TestCreateRoot(t *testing.T) {
	m, _ := testManager(t)
	root := newRepo(t)
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "original", 0o644)

	addTemplate(t, m, "root", map[string]string{"workspace.yaml": "root: " + root + "\n"})
	ws, err := m.Create(context.Background(), CreateOptions{Name: "r", Template: "root"})
	must(t, err)
	if got := runGit(t, ws.Dir, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want clean", got)
	}

	// a link in the root repository must not lead to writing outside
	must(t, os.Symlink(outside, filepath.Join(root, "link")))
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-m", "link")
	addTemplate(t, m, "link", map[string]string{"workspace.yaml": "root: " + root + "\n", "link": "changed"})
	if _, err := m.Create(context.Background(), CreateOptions{Name: "l", Template: "link"}); err == nil {
		t.Error("writing through a link expected an error")
	}
	if read(t, outside) != "original" {
		t.Error("file outside of the workspace was changed")
	}

	commit(t, root, ".workspace/x", "x")
	dest := filepath.Join(t.TempDir(), "dest")
	if _, err := m.Create(context.Background(), CreateOptions{Name: "s", Template: "root", Destination: dest}); err == nil {
		t.Error("root with .workspace expected an error")
	}
	if exists(dest) {
		t.Error("destination is not cleaned up")
	}
}

func TestCreateFailures(t *testing.T) {
	m, _ := testManager(t)
	addTemplate(t, m, "bad", map[string]string{"workspace.yaml": "version: 1\n", "a": "a", "x.gtmpl": "{{ .unknown }}"})
	dest := t.TempDir()
	if _, err := m.Create(context.Background(), CreateOptions{Name: "a", Template: "bad", Destination: dest}); err == nil {
		t.Error("unknown variable expected an error")
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Errorf("existing destination should be kept and empty: %v, %v", entries, err)
	}
	if _, err := m.Get("a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() = %v, want ErrNotFound", err)
	}

	// kept when only a repository or a task fails
	addTemplate(t, m, "norepo", map[string]string{
		"workspace.yaml":                "version: 1\n",
		".workspace/repos.lst":          "a;/does/not/exist\n",
		".workspace/tasks/setup/10-run": "#!/bin/sh\ntouch ran\n",
	})
	ws, err := m.Create(context.Background(), CreateOptions{Name: "b", Template: "norepo"})
	if err == nil || ws.Name != "b" {
		t.Fatalf("Create() = %v, %v", ws, err)
	}
	if _, err := m.Get("b"); err != nil {
		t.Error(err)
	}
	if exists(filepath.Join(ws.Dir, "ran")) {
		t.Error("setup should not run after a failed clone")
	}

	for name, config := range map[string]string{
		"typo": "basedir: x\n", "badvar": "variables: [{name: a-b}]\n", "reserved": "variables: [{name: workspace_name}]\n",
		"relative": "base_dir: some/where\n",
	} {
		addTemplate(t, m, name, map[string]string{"workspace.yaml": config})
		if _, err := m.Create(context.Background(), CreateOptions{Name: name, Template: name}); err == nil {
			t.Errorf("template %s expected an error", name)
		}
	}
}

func TestTasksStopAtFailure(t *testing.T) {
	m, _ := testManager(t)
	ws, err := m.Create(context.Background(), CreateOptions{Name: "a"})
	must(t, err)
	write(t, ws.MetaPath("tasks/update/10"), "#!/bin/sh\nexit 3\n", 0o755)
	write(t, ws.MetaPath("tasks/update/20"), "#!/bin/sh\ntouch ran\n", 0o755)
	if _, err := m.Update(context.Background(), ws); err == nil {
		t.Error("expected an error")
	}
	if exists(filepath.Join(ws.Dir, "ran")) {
		t.Error("second task was executed")
	}
}

func TestUpdateAndStatus(t *testing.T) {
	m, _ := testManager(t)
	ctx := context.Background()
	ws, err := m.Create(ctx, CreateOptions{Name: "a"})
	must(t, err)

	names := []string{"behind", "current", "detached", "dirty", "diverged", "missing"}
	origin := map[string]string{}
	var list strings.Builder
	for _, name := range names {
		origin[name] = newRepo(t)
		list.WriteString(name + ";" + origin[name] + "\n")
	}
	write(t, ws.MetaPath("repos.lst"), list.String(), 0o600)
	results, err := m.Update(ctx, ws)
	must(t, err)
	for _, result := range results {
		if result.Action != ActionCloned {
			t.Errorf("%s: %s %s", result.Path, result.Action, result.Reason)
		}
	}

	at := func(name string) string { return filepath.Join(ws.Dir, name) }
	commit(t, origin["behind"], "new", "x")
	commit(t, origin["dirty"], "new", "x")
	write(t, filepath.Join(at("dirty"), "README"), "mine", 0o644)
	commit(t, origin["diverged"], "new", "x")
	commit(t, at("diverged"), "mine", "x")
	runGit(t, at("detached"), "checkout", "--detach")
	must(t, os.RemoveAll(at("missing")))

	results, err = m.Update(ctx, ws)
	must(t, err)
	want := map[string]Action{
		"behind": ActionUpdated, "current": ActionUpToDate, "detached": ActionSkipped,
		"dirty": ActionSkipped, "diverged": ActionSkipped, "missing": ActionCloned,
	}
	for _, result := range results {
		if result.Action != want[result.Path] {
			t.Errorf("%s: %s (%s), want %s", result.Path, result.Action, result.Reason, want[result.Path])
		}
	}
	if read(t, filepath.Join(at("dirty"), "README")) != "mine" {
		t.Error("local change is lost")
	}

	must(t, os.RemoveAll(at("missing")))
	must(t, os.RemoveAll(filepath.Join(at("current"), ".git")))
	statuses, err := m.Status(ctx, ws)
	must(t, err)
	got := map[string]RepoStatus{}
	for _, status := range statuses {
		got[status.Path] = status
	}
	if s := got["diverged"]; s.Ahead != 1 || s.Behind != 1 || s.Branch != "main" || s.Dirty {
		t.Errorf("diverged = %+v", s)
	}
	if s := got["dirty"]; !s.Dirty || s.Behind != 1 {
		t.Errorf("dirty = %+v", s)
	}
	if s := got["detached"]; s.Branch != "" || s.Err != nil {
		t.Errorf("detached = %+v", s)
	}
	if !got["missing"].Missing || got["current"].Err == nil {
		t.Errorf("missing = %+v, current = %+v", got["missing"], got["current"])
	}
}

func TestResolve(t *testing.T) {
	m, _ := testManager(t)
	_, err := m.Create(context.Background(), CreateOptions{Name: "a"})
	must(t, err)
	if _, err := m.Resolve(""); !errors.Is(err, ErrNotActive) {
		t.Errorf("Resolve() = %v, want ErrNotActive", err)
	}
	t.Setenv(EnvName, "a")
	if ws, err := m.Resolve(""); err != nil || ws.Name != "a" {
		t.Errorf("Resolve() = %v, %v", ws, err)
	}
}

func TestBackup(t *testing.T) {
	m, _ := testManager(t)
	ctx := context.Background()
	ws, err := m.Create(ctx, CreateOptions{Name: "a"})
	must(t, err)
	write(t, ws.MetaPath("tasks/backup/10"), "#!/bin/sh\necho dump > dump\n", 0o755)
	must(t, os.Symlink("dump", filepath.Join(ws.Dir, "link")))

	if _, err := m.Backup(ctx, ws, filepath.Join(ws.Dir, "x.tar.gz")); err == nil {
		t.Error("archive inside of the workspace expected an error")
	}
	archive, err := m.Backup(ctx, ws, "")
	must(t, err)
	if archive != ws.Dir+".tar.gz" {
		t.Errorf("archive = %s", archive)
	}
	if _, err := m.Backup(ctx, ws, ""); !errors.Is(err, ErrExists) {
		t.Errorf("second backup = %v, want ErrExists", err)
	}

	fh, err := os.Open(archive)
	must(t, err)
	defer func() { _ = fh.Close() }()
	gzr, err := gzip.NewReader(fh)
	must(t, err)
	found := map[string]string{}
	for tr := tar.NewReader(gzr); ; {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		must(t, err)
		content, err := io.ReadAll(tr)
		must(t, err)
		found[header.Name] = string(content) + header.Linkname
	}
	if found["a/dump"] != "dump\n" || found["a/link"] != "dump" || found["a/.workspace/config.yaml"] == "" {
		t.Errorf("archive contains %v", found)
	}
}

func TestRemove(t *testing.T) {
	m, home := testManager(t)
	ctx := context.Background()
	ws, err := m.Create(ctx, CreateOptions{Name: "a"})
	must(t, err)
	write(t, ws.MetaPath("tasks/destroy/10"), "#!/bin/sh\ntouch \"$HOME/destroyed\"\nrm -f keep\n", 0o755)
	write(t, filepath.Join(ws.Dir, "keep"), "x", 0o600)

	var asked []string
	err = m.Remove(ctx, ws, RemoveOptions{Backup: true, Confirm: func(paths []string) (bool, error) {
		asked = paths
		return false, nil
	}})
	if !errors.Is(err, ErrAborted) || len(asked) != 2 || !exists(filepath.Join(ws.Dir, "keep")) || exists(ws.Dir+".tar.gz") {
		t.Fatalf("declined remove: %v, asked %v", err, asked)
	}

	// a failed backup stops the removal
	write(t, ws.Dir+".tar.gz", "older backup", 0o600)
	if err := m.Remove(ctx, ws, RemoveOptions{Backup: true}); err == nil || exists(filepath.Join(home, "destroyed")) {
		t.Fatalf("remove with a failing backup: %v", err)
	}
	must(t, os.Remove(ws.Dir+".tar.gz"))

	must(t, m.Remove(ctx, ws, RemoveOptions{Backup: true}))
	if exists(ws.Dir) || !exists(ws.Dir+".tar.gz") || !exists(filepath.Join(home, "destroyed")) {
		t.Error("workspace is not removed as expected")
	}
	if _, err := m.Get("a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() = %v", err)
	}
	// the backup is made before the destroy tasks
	out, err := exec.Command("tar", "-tzf", ws.Dir+".tar.gz").Output()
	must(t, err)
	if !strings.Contains(string(out), "a/keep\n") {
		t.Errorf("backup contains:\n%s", out)
	}
}

func TestRemoveRefusesOtherDirectory(t *testing.T) {
	m, home := testManager(t)
	ctx := context.Background()
	ws, err := m.Create(ctx, CreateOptions{Name: "a"})
	must(t, err)
	other := filepath.Join(home, "precious")
	write(t, filepath.Join(other, "file"), "x", 0o600)
	registration := filepath.Join(m.RegistryDir, "b")

	for _, dir := range []string{other, ws.Dir} {
		write(t, registration, dir+"\n", 0o600)
		b, err := m.Get("b")
		must(t, err)
		if err := m.Remove(ctx, b, RemoveOptions{}); err == nil {
			t.Errorf("removing %s expected an error", dir)
		}
		if !exists(dir) {
			t.Fatalf("%s is removed", dir)
		}
	}

	// only the registration is left
	write(t, registration, filepath.Join(home, "gone")+"\n", 0o600)
	b, err := m.Get("b")
	must(t, err)
	must(t, m.Remove(ctx, b, RemoveOptions{}))
	if exists(registration) {
		t.Error("registration still exists")
	}
}

func TestList(t *testing.T) {
	m, _ := testManager(t)
	if entries, err := m.List(); err != nil || len(entries) != 0 {
		t.Errorf("List() = %v, %v", entries, err)
	}
	for _, name := range []string{"b", "a"} {
		_, err := m.Create(context.Background(), CreateOptions{Name: name})
		must(t, err)
	}
	b, err := m.Get("b")
	must(t, err)
	must(t, os.RemoveAll(b.Dir))
	entries, err := m.List()
	must(t, err)
	if len(entries) != 2 || entries[0].Name != "a" || entries[0].Err != nil || !errors.Is(entries[1].Err, os.ErrNotExist) {
		t.Errorf("List() = %+v", entries)
	}
}

func TestImportTemplate(t *testing.T) {
	m, _ := testManager(t)
	ctx := context.Background()
	repo := newRepo(t)
	yes := func(TemplateImport) (bool, error) { return true, nil }

	if _, err := m.ImportTemplate(ctx, repo, "x", yes); err == nil {
		t.Error("repository without workspace.yaml expected an error")
	}
	commit(t, repo, "workspace.yaml", "version: 1.0.0\n")
	commit(t, repo, ".workspace/tasks/setup/10-x", "#!/bin/sh\n")

	var seen TemplateImport
	_, err := m.ImportTemplate(ctx, repo, "x", func(pending TemplateImport) (bool, error) {
		seen = pending
		return false, nil
	})
	if !errors.Is(err, ErrAborted) || !slices.Equal(seen.Code, []string{".workspace/tasks/setup/10-x"}) || seen.Commit == "" {
		t.Errorf("declined import: %v, %+v", err, seen)
	}
	if entries, err := os.ReadDir(m.TemplateDir); err != nil || len(entries) != 0 {
		t.Errorf("left after declined import: %v, %v", entries, err)
	}

	_, err = m.ImportTemplate(ctx, repo, "x", yes)
	must(t, err)
	if _, err := m.ImportTemplate(ctx, repo, "x", yes); !errors.Is(err, ErrExists) {
		t.Errorf("second import = %v", err)
	}
	templates, err := m.Templates()
	must(t, err)
	if len(templates) != 2 || templates[0].Name != "default" || templates[1].Name != "x" {
		t.Errorf("Templates() = %+v", templates)
	}
	ws, err := m.Create(ctx, CreateOptions{Name: "w", Template: "x"})
	must(t, err)
	if exists(filepath.Join(ws.Dir, ".git")) {
		t.Error(".git of the template is copied")
	}
}

func TestActivate(t *testing.T) {
	const script = `set -eu
PS1='$ '
before="$PATH"
. "$1"
echo "$WORKSPACE|$WSDIR|$PS1|$MARK"
case "$PATH" in "$WSDIR/.workspace/bin:$before") echo path ok;; esac
. "$2"
echo "$WORKSPACE|$PS1"
deactivate
echo "${WORKSPACE-unset}|${WSDIR-unset}|$PS1|${MARK-unset}"
[ "$PATH" = "$before" ] && echo restored
command -v deactivate workspace_deactivate || echo gone
`
	m, _ := testManager(t)
	must(t, os.Unsetenv(EnvName)) // testManager restores them
	must(t, os.Unsetenv(EnvDir))
	// a directory that needs quoting
	dir := filepath.Join(t.TempDir(), `it's a $(touch x) "dir"`)
	one, err := m.Create(context.Background(), CreateOptions{Name: "one", Destination: dir})
	must(t, err)
	two, err := m.Create(context.Background(), CreateOptions{Name: "two"})
	must(t, err)

	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(err)
			}
			write(t, one.MetaPath(shell+".env"), "MARK="+shell+"\nworkspace_on_deactivate() { unset MARK; }\n", 0o600)
			args := map[string][]string{"bash": {"--norc", "-c"}, "zsh": {"-f", "-c"}}[shell]
			args = append(args, script, shell, one.MetaPath("bin/activate"), two.MetaPath("bin/activate"))
			out, err := exec.Command(path, args...).CombinedOutput()
			want := "one|" + one.Dir + "|(one) $ |" + shell + "\npath ok\ntwo|(two) $ \nunset|unset|$ |unset\nrestored\ngone\n"
			if err != nil || string(out) != want {
				t.Errorf("%v, got:\n%s\nwant:\n%s", err, out, want)
			}
		})
	}
}

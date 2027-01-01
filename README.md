# workspace

Creates and maintains workspaces: directories holding the repositories and
configuration needed to focus on one task. It is a Go library first and a
command second. The design is in [ASSIGNMENT.md](ASSIGNMENT.md).

## Install

```sh
./build.sh install
```

or download a release. After that `workspace upgrade` installs newer releases.

## Usage

```sh
workspace setup             # once, creates the directories and default template
workspace create myproject -d "What it is about"
source ~/Workspace/myproject/.workspace/bin/activate

workspace status            # branch, dirty, ahead, behind, missing
workspace update            # clone missing repositories, fast-forward others
deactivate

workspace list --full
workspace backup myproject  # creates ~/Workspace/myproject.tar.gz
workspace remove myproject
```

`update` and `status` use the active workspace unless a name is given.

Add repositories to `.workspace/repos.lst` as `path;url[;branch]` and run
`workspace update` to clone them. Executables in `.workspace/tasks/<task>/` run
in lexical order, for the tasks `setup`, `update`, `backup` and `destroy`.

If a repository cannot be cloned during `create`, the workspace is kept but its
setup tasks are not executed. `workspace update` clones the repository, but
does not execute the setup tasks.

### Setup

`setup` creates what does not exist yet, and never changes what does:

- `~/.local/state/workspace/`, where workspaces are registered
- `~/.config/workspace/templates/default/`, a copy of the embedded default
  template for you to change. It is used instead of the embedded one.
- the `base_dir` of the default template, `~/Workspace` unless changed

It is optional: the other commands also create the directories they need.

### Activation

`activate` sets `WORKSPACE`, `WSDIR`, `PATH` and the prompt, and sources
`.workspace/bash.env` or `.workspace/zsh.env`. `deactivate` restores the
variables. To undo what the env files do, define a function named
`workspace_on_deactivate` in them.

A python venv also defines `deactivate`. If you used one inside the workspace,
leave the workspace with `workspace_deactivate`.

## Templates

Templates are directories in `~/.config/workspace/templates/`, or are imported
with `workspace template import <url>`. Their files are copied to the workspace.
Files ending in `.gtmpl` are rendered as Go
[text/template](https://pkg.go.dev/text/template) and lose that suffix.

Every template has a `workspace.yaml`, in which everything is optional:

```yaml
---
description: What the template is for
version: "1.0.0"
base_dir: ~/Workspace             # where workspaces are created
root: git@github.com:me/root.git  # cloned first, as the workspace directory
variables:
  - name: author
    description: Name of the author
    default: me
```

Use a variable as `{{ .author }}`. Always available are `workspace_name`,
`workspace_dir`, `workspace_description` and `workspace_template`.

**Templates can contain code that runs with your permissions.** Only import
those you trust.

## Library

```go
manager, err := workspace.New()
if err != nil {
    return err
}
ws, err := manager.Create(ctx, workspace.CreateOptions{Name: "myproject"})
```

`manager.Adopt` turns an existing directory into a workspace by adding only the
`.workspace` directory. `workspace.FindRepos` finds the repositories in it.

The library does not prompt: questions and confirmations are callbacks. The
`update` package upgrades any application released on GitHub with the same asset
names.

## Release

Push a tag like `v1.2.3`. The release workflow tests, builds and publishes it.

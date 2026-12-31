In tmux-project (https://github.com/jvzantvoort/tmux-project) I've
started to separate different workspaces using tmux, bash and
environment manipulation.

In this project I want to create a tool that creates and maintains
workspaces.

## Workspaces

A workspace is like a project in tmux-project collection of
repositories and configurations that help focus the efforts of the
user to that one task.

Workspaces in general are oriented towards development but can also
be aimed at daily operations for platform / application teams.

Every workspace has a root directory with is defined at creation.

In the root directory the ".workspace" directory will also be
created. It contains the metadata for that project.

The approach w.r.t. accessing the workspace is based on python's
"venv" tool; the .workspace directory will contain a
.workspace/bin/activate script the user is expected to source.

The activate script also sets the WORKSPACE environment variable to
the name of the workspace and WSDIR to the full path to the
workspace. It also defines a ``deactivate`` function that restores the
previous environment, as in venv.

Workspaces are centrally registered in
~/.local/state/workspace/<workspacename>

**Note**: this file only contains the path to the workspace. All
other configuration is handled in the .workspace directory.

All workspaces must have a unique name. As the name is also used as a
filename it is restricted to the characters ``[A-Za-z0-9._-]`` and may
not start with a "." or "-".

If no destination is given at creation the workspace is created in
``<base_dir>/<workspacename>``. ``base_dir`` can be set in the
``workspace.yaml`` of the template and defaults to ``~/Workspace``.

The .workspace directory contains a number of targets at the very
least:

```
.workspace/
├── bin/
│   └── activate        # the "activate" script
├── config.yaml         # configuration of the workspace
├── repos.lst           # list of repository destinations and urls
│                       # used in the workspace
├── tasks/              # Common tasks
│   ├── destroy/        # executed when a project is destroyed
│   ├── backup/         # executed when a project is backed up
│   ├── setup/          # executed when the project is created
│   └── update/         # executed when project update is invoked
├── bash.env            # bash environment
└── zsh.env             # zsh environment
```

**Note**: empty or non existing task are ignored.

Tasks are the executable files in the task directory. They are executed
in lexical order with the root of the workspace as working directory
and WORKSPACE and WSDIR set. Execution stops at the first failure,
which also fails the command.

Example ``config.yaml`` content:

```yaml
---
name: Workspace name
description: Long description of the workspace
template: name of the source template
version:
  workspace: version of the workspace tool that created the workspace
  template: version of the template that created or updated the workspace
answers:               # answers to the questions posed by the template
  variable: value
```

Example ``repos.lst`` content:

```
work/someproject;git@github.com:jvzantvoort/someproject.git
```

**Note**: the first part is the location in the workspace the second
part is the url of the repository. An optional third is the branch
in that project. Unless specified the default branch is assumed.

## Templates

Workspaces are generally created from workspace templates or
templates for short. A template should behave similar to the python
copier tool. That being:

- targets ending in .gtmpl are templated files like .jinja files in
  copier.
- variables used in the templates are mentioned in a configfile
  (workspace.yaml) in the root of the template. Their descriptions
  and defaults are maintained in that file. The answers are stored in
  the .workspace/config.yaml of the workspace.
- Updating of the workspace from the source data will not be
  addressed for now.

Additionally

- templates are sourced from a local directory in
  ``~/.config/workspace/templates/``
- templates can be imported from git through the tooling (see the
  ``template`` command).
- a "default" template is embedded in the binary. It is used if there
  is no "default" template in the local directory.
- if in the ``workspace.yaml`` ``base_dir`` is defined workspaces are
  created in that directory, unless a destination is given. A leading
  "~" is expanded to the home directory of the user.
- if in the ``workspace.yaml`` ``root`` is defined that git
  repository will be checked out first to the destination directory.
  Subsequent actions like adding templated files will be handled
  afterwards.

## Commands

Base command is ``workspace``. 

Global Flags:
```
  -v, --verbose   Verbose logging
```

### setup

Creates the directories and files to start using the tool. What already
exists is not changed, so it can be repeated.

```
Usage:
  workspace setup [flags]

Flags:
  -h, --help      help for setup
```

Steps:

- create ~/.local/state/workspace/
- create ~/.config/workspace/templates/
- copy the embedded default template to the "default" template in that
  directory, skipping files that exist
- create the base_dir of the default template

### create

```
Usage:
  workspace create <name> [<destination>] [flags]

Flags:
  -d, --description string   Description of the workspace
  -h, --help                 help for create
  -t, --template string      Template of project (default "default")
```

Steps:

- check if the name is valid and the workspace does not already exist
- check that the destination does not exist or is empty, fail otherwise
- if root is defined clone to dest, fail if the clone already contains
  a .workspace directory
- if root is defined add .workspace/ to .git/info/exclude of the clone,
  so it does not show up as untracked
- create the .workspace folder and default targets
- ask the questions posed by the template if needed
- insert the targets and apply the templates
- register the workspace
- clone the repositories listed in .workspace/repos.lst
- if exists execute the actions in .workspace/tasks/setup


### backup

Creates a compressed TAR (.tar.gz) backup of a workspace. The archive
defaults to <directory>.tar.gz and must be located outside of the
workspace.

```
Usage:
  workspace backup <name> [flags]

Flags:
  -o, --output string   Archive file (default "<directory>.tar.gz")
  -r, --remove          Remove the workspace after
  -h, --help            help for backup
```

Steps:

- check if the workspace exists
- if exists execute the actions in .workspace/tasks/backup
- create an archive of the workspace
- if asked remove the workspace, following the steps of ``remove``
  (including the confirmation)

### list

List the available workspaces

```
Usage:
  workspace list [flags]

Flags:
  -f, --full   Print full
  -h, --help   help for list
```

### remove

Remove a workspace: its workspace directory and its registration file
in ~/.local/state/workspace/

The paths to be removed are listed first and you are asked to confirm,
unless --yes is given. Use --backup to create <directory>.tar.gz before
anything is removed.

```
Usage:
  workspace remove <workspace> [flags]

Flags:
  -b, --backup    Backup the workspace before removal
  -h, --help      help for remove
  -y, --yes       Do not ask for confirmation
```

Steps:

- check if the workspace exists
- list the paths to be removed and ask for confirmation
- create an archive of the workspace if asked, stop if this fails
- if exists execute the actions in .workspace/tasks/destroy
- remove the workspace directory and the registration file

### update

Updates a workspace. Without a name the active workspace is used.

```
Usage:
  workspace update [<name>] [flags]

Flags:
  -h, --help      help for update
```

Steps:

- determine the workspace: the name if given, WORKSPACE otherwise. Fail
  if neither is defined
- loop through the contents of .workspace/repos.lst, clone missing
  repos and update the others
- updates are fast-forward only. Dirty or diverged repos are skipped
  and reported
- if exists execute the actions in .workspace/tasks/update

### status

Reports the status of the workspace. Without a name the active
workspace is used.

For every repository in .workspace/repos.lst it reports the branch, if
it is dirty, how far it is ahead or behind its upstream and if it is
missing.

```
Usage:
  workspace status [<name>] [flags]

Alias
  st

Flags:
  -h, --help      help for status
```

### template

Manages the templates in ~/.config/workspace/templates/

```
Usage:
  workspace template import <url> [<name>] [flags]
  workspace template list [flags]

Flags:
  -h, --help      help for template
  -y, --yes       Do not ask for confirmation (import)
```

**Note**: templates can contain tasks and can therefore execute
arbitrary code. On import the source and the tasks in the template are
shown and the user is asked to confirm.

### version

Reports the version of the package.

### upgrade

Upgrade the package if a newer version exists. This uses the same
mechanism as ``tmux-project update`` (see the ``update`` package in
tmux-project).

```
Usage:
  workspace upgrade [flags]

Flags:
  -f, --force     Upgrade even if already up to date
  -h, --help      help for upgrade
```

Steps:

- get the latest release from the GitHub API
- compare it to the running version, stop if that is up to date.
  Development builds are only replaced with --force
- find the archive for this platform and its checksum in the release,
  fail if either is missing
- download both to a temporary directory and verify the sha256 checksum
- unpack the archive and replace the binaries in the directory of the
  running executable. Every binary is written next to its target and
  renamed over it, so it is replaced atomically

The release workflow has to provide the matching assets for every
platform:

```
workspace.<version>.<os>.<arch>.tar.gz
workspace.<version>.<os>.<arch>.tar.gz.sha256
```

## Structure / background

github:

* add all workflows needed to handle builds, tags, releases,
  dependencies and govulncheck

Recommended libraries:

* github.com/fatih/color
* github.com/olekukonko/tablewriter
* github.com/sirupsen/logrus
* github.com/spf13/cobra

Allow for the addition of commands to build the workspace command
tree in ``cmd/workspace``.

In the future I want to incorporate this into tmux-project and use
this to replace much of the functionality. This means this package
is a library first, command second.


package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	log "github.com/sirupsen/logrus"
)

// Task is an event for which a workspace can have executables, stored in
// .workspace/tasks/<task>/
type Task string

// The supported tasks
const (
	TaskSetup   Task = "setup"
	TaskUpdate  Task = "update"
	TaskBackup  Task = "backup"
	TaskDestroy Task = "destroy"
)

var allTasks = []Task{TaskDestroy, TaskBackup, TaskSetup, TaskUpdate}

// runTasks executes the executables of a task in lexical order. It stops at
// the first failure.
func (m *Manager) runTasks(ctx context.Context, ws Workspace, task Task) error {
	dir := ws.MetaPath("tasks", string(task))
	entries, err := os.ReadDir(dir) // sorted by name
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := ws.MetaPath("tasks", string(task), entry.Name())
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
			log.Debugf("ignoring %s: not an executable file", path)
			continue
		}
		log.Infof("executing %s task %s", task, entry.Name())
		cmd := exec.CommandContext(ctx, path) // #nosec G204 - executing these is the purpose
		cmd.Dir = ws.Dir
		cmd.Env = append(os.Environ(), EnvName+"="+ws.Name, EnvDir+"="+ws.Dir)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = m.Stdin, m.Stdout, m.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s task %s: %w", task, entry.Name(), err)
		}
	}
	return nil
}

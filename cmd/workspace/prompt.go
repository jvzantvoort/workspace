package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jvzantvoort/workspace"
)

// prompter asks questions. The questions go to stderr, so they are visible
// when the output is redirected.
type prompter struct {
	ctx context.Context
	in  *bufio.Reader
	out io.Writer
}

func newPrompter(ctx context.Context) *prompter {
	return &prompter{ctx: ctx, in: bufio.NewReader(os.Stdin), out: os.Stderr}
}

// readLine returns io.EOF if there is no more input
func (p *prompter) readLine() (string, error) {
	type result struct {
		line string
		err  error
	}
	// reading cannot be interrupted, so wait for it or for Ctrl-C
	done := make(chan result, 1)
	go func() {
		line, err := p.in.ReadString('\n')
		if line != "" {
			err = nil
		}
		done <- result{strings.TrimSpace(line), err}
	}()
	select {
	case <-p.ctx.Done():
		return "", p.ctx.Err()
	case res := <-done:
		return res.line, res.err
	}
}

// ask returns the answer to a question of a template
func (p *prompter) ask(variable workspace.Variable) (string, error) {
	question := variable.Description
	if question == "" {
		question = variable.Name
	}
	if variable.Default != "" {
		question += " [" + variable.Default + "]"
	}
	_, _ = fmt.Fprintf(p.out, "%s: ", question)
	answer, err := p.readLine()
	if errors.Is(err, io.EOF) && variable.Default != "" {
		err = nil
	}
	if err != nil {
		return "", fmt.Errorf("no answer for %s: %w", variable.Name, err)
	}
	if answer == "" {
		answer = variable.Default
	}
	return answer, nil
}

// confirm returns true only if the answer is yes
func (p *prompter) confirm(question string) (bool, error) {
	_, _ = fmt.Fprintf(p.out, "%s [y/N] ", question)
	answer, err := p.readLine()
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(answer)
	return answer == "y" || answer == "yes", nil
}

// confirmRemove lists the paths and asks if they can be removed
func (p *prompter) confirmRemove(paths []string) (bool, error) {
	_, _ = fmt.Fprintln(p.out, "This will be removed:")
	for _, path := range paths {
		_, _ = fmt.Fprintf(p.out, "  %s\n", path)
	}
	return p.confirm("Continue?")
}

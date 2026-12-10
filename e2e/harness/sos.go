package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/require"
)

// sosBin is the binary under test, and fakeGHDir the directory holding the fake
// gh, both located once per run.
var sosBin, fakeGHDir string

// Main locates the binary and the fake gh once, before anything runs, then runs
// the tests and exits with their status. Go only calls a TestMain that sits in
// the test package itself, so that TestMain hands its m to this.
func Main(m *testing.M) {
	var err error

	sosBin, err = findBinary()

	// Only look for the fake once the binary is found, so err holds the first problem.
	if err == nil {
		fakeGHDir, err = findFakeGH()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// findFakeGH locates the directory holding the fake gh built by `just e2e`,
// e2e/bin, below the working directory go test gives the suite.
func findFakeGH() (string, error) {
	dir, err := filepath.Abs("bin")

	if err != nil {
		return "", err
	}

	if _, err := os.Stat(filepath.Join(dir, "gh")); err != nil {
		return "", fmt.Errorf("fake gh not found in %s\nrun `just e2e`, which builds it first", dir)
	}

	return dir, nil
}

// findBinary locates the sos binary built by `just build`. Go runs a test
// binary with its working directory set to the directory of the package under
// test, here <repo>/e2e rather than this package's, so the repo root, where
// the binary lands, is one level up.
func findBinary() (string, error) {
	// SOS_BIN runs the suite against another binary, like a release build.
	if bin := os.Getenv("SOS_BIN"); bin != "" {
		return filepath.Abs(bin)
	}

	path, err := filepath.Abs(filepath.Join("..", "sos"))

	if err != nil {
		return "", err
	}

	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("sos binary not found at %s\nrun `just e2e`, which builds it first", path)
	}

	return path, nil
}

// Result is one sos invocation's observable output.
type Result struct {
	t      *testing.T
	Stdout string
	Stderr string
	Code   int
}

// terminalDeadline bounds a run under SOSTerminal. sos only talks to the fake
// gh and local repositories, so a run still going after it is waiting on a
// question the input did not answer.
const terminalDeadline = 10 * time.Second

// SOS runs the binary in the repo, with no input.
func (r *Repo) SOS(args ...string) Result {
	r.t.Helper()

	return r.run(r.command(context.Background(), args), args)
}

// SOSTerminal runs the binary in the repo with stdin on a pseudo-terminal, as
// a person at a terminal would, and types input into it. stdout and stderr
// stay pipes, so a test still tells them apart. sos is killed after
// terminalDeadline, so a question nobody answers fails the test instead of
// hanging it.
func (r *Repo) SOSTerminal(input string, args ...string) Result {
	r.t.Helper()

	// ptmx is the side a person types into, tty the terminal sos reads.
	ptmx, tty, err := pty.Open()
	require.NoError(r.t, err)

	defer func() {
		_ = ptmx.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), terminalDeadline)

	// Release the context's timer once sos is done.
	defer cancel()

	cmd := r.command(ctx, args)
	cmd.Stdin = tty

	// The terminal echoes what is typed back to ptmx, so read it away before it can fill up and block the typing.
	go func() {
		_, _ = io.Copy(io.Discard, ptmx)
	}()

	// Typed before sos starts: the terminal holds each line until sos reads it.
	_, err = ptmx.WriteString(input)
	require.NoError(r.t, err)

	// Log the input, so a failing test shows what was typed.
	r.t.Logf("typed %q", input)

	res := r.run(cmd, args)

	// sos holds its own copy, so closing this one once it exits ends the echo reader.
	_ = tty.Close()

	require.NoError(r.t, ctx.Err(),
		"sos was still running after %s: it is likely waiting on a question the input did not answer", terminalDeadline)

	return res
}

// command builds an sos run in the repo, killed when ctx ends.
func (r *Repo) command(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, sosBin, args...)

	cmd.Dir = r.Dir

	// The fake gh, so no run can reach the real one. Go keeps the last PATH.
	cmd.Env = append(cmd.Environ(), r.GitHub.env()...)

	// Stop waiting 10s after a killed sos if a child, like gh, still holds its pipes.
	cmd.WaitDelay = 10 * time.Second

	return cmd
}

// run runs cmd, logs it, and returns what it did.
func (r *Repo) run(cmd *exec.Cmd, args []string) Result {
	r.t.Helper()

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	code := 0
	err := cmd.Run()

	// A non-zero exit is a result to check. Failing to start sos breaks the test.
	if err != nil {
		exit, ok := errors.AsType[*exec.ExitError](err)
		require.True(r.t, ok, "could not run %s: %v", sosBin, err)
		code = exit.ExitCode()
	}

	// Log the run, so a failing test shows the command and everything sos said.
	r.t.Logf("$ sos %s\nexit %d\nstdout:\n%s\nstderr:\n%s",
		strings.Join(args, " "), code, stdout.String(), stderr.String())

	return Result{t: r.t, Stdout: stdout.String(), Stderr: stderr.String(), Code: code}
}

// Succeeds asserts exit 0.
func (res Result) Succeeds() Result {
	res.t.Helper()
	return res.exits(0, "succeed")
}

// FailsUsage asserts exit 2: bad invocation or environment.
func (res Result) FailsUsage() Result {
	res.t.Helper()
	return res.exits(2, "fail with a usage error (exit 2)")
}

// Refuses asserts exit 1: sos declined on purpose.
func (res Result) Refuses() Result {
	res.t.Helper()
	return res.exits(1, "refuse (exit 1)")
}

// Says asserts that some output mentioned substr, on either stream.
func (res Result) Says(substr string) Result {
	res.t.Helper()
	require.Contains(res.t, res.Stdout+res.Stderr, substr,
		"stdout:\n%s\nstderr:\n%s", res.Stdout, res.Stderr)
	return res
}

// exits fails the test unless sos exited with want; what says what was
// expected, in words, for the failure message.
func (res Result) exits(want int, what string) Result {
	res.t.Helper()

	require.Equal(res.t, want, res.Code,
		"expected sos to %s\nstdout:\n%s\nstderr:\n%s", what, res.Stdout, res.Stderr)

	return res
}

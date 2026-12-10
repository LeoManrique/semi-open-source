// Package github runs every gh call sos makes, so the rules for running gh
// live in one place: the deadline, a missing gh, and which failure means a
// repository that is not there.
package github

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// deadline bounds every gh call. Each one only exchanges a few fields, so one
// that takes longer is a host that drops packets, not a slow answer.
const deadline = 20 * time.Second

// notFound is the part of the message for a repository that does not exist,
// or that the user cannot see. GitHub's API words it, not gh.
const notFound = "Could not resolve to a Repository"

// fields is what View asks gh for, every field of Repo.
const fields = "id,url,sshUrl,isPrivate,isEmpty"

// ErrNotInstalled is a gh that cannot be found, which only installing it fixes.
var ErrNotInstalled = errors.New("gh is not installed or not on PATH: install it from https://cli.github.com, then run `gh auth login`")

// Repo is what sos reads about a repository on GitHub.
type Repo struct {
	ID        string `json:"id"` // GitHub's node id, the same under any URL
	URL       string `json:"url"`
	SSHURL    string `json:"sshUrl"`
	IsPrivate bool   `json:"isPrivate"`
	IsEmpty   bool   `json:"isEmpty"`
}

// Error is a gh call that failed, with what gh said.
type Error struct {
	Args   []string
	Stderr string
	Err    error // what os/exec reported, so callers can still reach it
}

func (e *Error) Error() string {
	return fmt.Sprintf("gh %s: %s", strings.Join(e.Args, " "), e.Stderr)
}

// Unwrap exposes the underlying exec error to errors.Is and errors.AsType.
func (e *Error) Unwrap() error { return e.Err }

// View returns the repository gh knows as repo, an owner/name or a URL. The
// bool, found, is false only when GitHub says there is no such repository. Any
// other failure is an error, so a broken gh never passes for a missing
// repository, and neither does an answer without an id or a URL.
func View(repo string) (*Repo, bool, error) {
	out, err := run("repo", "view", repo, "--json", fields)

	// GitHub's words for a missing repository are an answer, not a failure.
	if ghErr, ok := errors.AsType[*Error](err); ok && strings.Contains(ghErr.Stderr, notFound) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, err
	}

	var info Repo

	err = json.UnmarshalRead(bytes.NewReader(out), &info)

	if err != nil {
		return nil, false, fmt.Errorf("reading gh repo view %s: %w", repo, err)
	}

	// The guards compare ids and init writes the URL, so an empty one must never pass.
	if info.ID == "" || info.URL == "" {
		return nil, false, fmt.Errorf("gh repo view %s gave no id or url", repo)
	}

	return &info, true, nil
}

// Login returns the login gh is authenticated as, which init suggests as the
// mirror's owner.
func Login() (string, error) {
	out, err := run("api", "user", "--jq", ".login")

	if err != nil {
		return "", err
	}

	login := strings.TrimSpace(string(out))

	if login == "" {
		return "", errors.New("gh api user gave no login")
	}

	return login, nil
}

// Protocol returns gh's git_protocol for github.com, ssh or https. gh auth
// login stores the choice per host, so the global value alone would miss it.
func Protocol() (string, error) {
	out, err := run("config", "get", "git_protocol", "-h", "github.com")

	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// Create makes name, an owner/name, a public repository on GitHub, empty and
// with no issues or wiki. It never passes --push or --source, which would send
// the private repository's history there.
func Create(name string) error {
	_, err := run("repo", "create", name, "--public", "--disable-issues", "--disable-wiki")

	return err
}

// run runs gh under the deadline and returns its stdout.
func run(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), deadline)

	// Release the context's timer once gh is done.
	defer cancel()

	cmd := exec.CommandContext(ctx, "gh", args...)

	// Keep gh's output plain JSON and its host github.com, whatever the user's environment sets. Go keeps a variable's last value.
	cmd.Env = append(cmd.Environ(), "CLICOLOR_FORCE=0", "GH_FORCE_TTY=", "GH_HOST=github.com")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Stop waiting 10s after gh exits if a child still holds its pipes.
	cmd.WaitDelay = 10 * time.Second

	err := cmd.Run()

	if err == nil {
		return stdout.Bytes(), nil
	}

	if errors.Is(err, exec.ErrNotFound) {
		return nil, ErrNotInstalled
	}

	// A killed gh reports "signal: killed", so the context tells whether the deadline ended it.
	if ctx.Err() != nil {
		return nil, fmt.Errorf("gh %s did not answer within %s", strings.Join(args, " "), deadline)
	}

	msg := strings.TrimSpace(stderr.String())

	// Some failures print nothing to stderr, so use exec's own error.
	if msg == "" {
		msg = err.Error()
	}

	return nil, &Error{Args: args, Stderr: msg, Err: err}
}

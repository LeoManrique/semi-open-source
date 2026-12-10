// Package ghstate is the GitHub the fake gh pretends to talk to: who is logged
// in, the repositories it knows, and every call sos made. The harness writes it
// and the fake reads and updates it, through one JSON file per test.
package ghstate

import (
	"encoding/json/v2"
	"os"
)

// Env names the variable that carries the state file's path to the fake.
const Env = "SOS_FAKEGH_STATE"

// State is one test's GitHub.
type State struct {
	Login    string     `json:"login"`
	Protocol string     `json:"protocol"`
	Repos    []Repo     `json:"repos"`
	Calls    [][]string `json:"calls"`
}

// Repo is one repository on the fake GitHub, backed by a bare repository on
// disk whose path stands in for its https URL.
type Repo struct {
	Name      string `json:"name"` // owner/name
	Dir       string `json:"dir"`
	ID        string `json:"id"`
	IsPrivate bool   `json:"isPrivate"`
	Exists    bool   `json:"exists"`
}

// SSHURL is the URL gh reports for git_protocol ssh. Nothing in a test can
// push to it, so a test only checks that sos wrote it.
func (r Repo) SSHURL() string {
	return "git@github.com:" + r.Name + ".git"
}

// Load reads the state file.
func Load(path string) (*State, error) {
	f, err := os.Open(path)

	if err != nil {
		return nil, err
	}

	defer func() {
		_ = f.Close()
	}()

	var s State

	if err := json.UnmarshalRead(f, &s); err != nil {
		return nil, err
	}

	return &s, nil
}

// Save replaces the state file.
func (s *State) Save(path string) error {
	f, err := os.Create(path)

	if err != nil {
		return err
	}

	if err := json.MarshalWrite(f, s); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

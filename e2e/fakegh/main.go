// Command gh is the fake GitHub CLI that the harness puts first on PATH, so no
// test can reach the real gh or GitHub. It answers only the calls sos makes,
// from the state file the harness names in SOS_FAKEGH_STATE, in gh's own words,
// and fails loudly on any other call.
package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/LeoManrique/semi-open-source/e2e/internal/ghstate"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// run answers one call and returns its exit code.
func run(args []string) int {
	path := os.Getenv(ghstate.Env)

	// Without a state there is no GitHub to answer from.
	if path == "" {
		return fail("%s is not set; gh runs only through the harness", ghstate.Env)
	}

	state, err := ghstate.Load(path)

	if err != nil {
		return fail("loading the state: %v", err)
	}

	// Record the call before answering, so a test sees an unexpected one too.
	state.Calls = append(state.Calls, args)

	code := answer(state, args)

	// Save after answering, since repo create changes the state.
	if err := state.Save(path); err != nil {
		return fail("saving the state: %v", err)
	}

	return code
}

// answer dispatches on the exact shape of each call sos makes.
func answer(state *ghstate.State, args []string) int {
	switch {
	case slices.Equal(args, []string{"api", "user", "--jq", ".login"}):
		fmt.Println(state.Login)
		return 0

	case slices.Equal(args, []string{"config", "get", "git_protocol", "-h", "github.com"}):
		fmt.Println(state.Protocol)
		return 0

	case len(args) == 5 && args[0] == "repo" && args[1] == "view" && args[3] == "--json":
		return view(state, args[2], args[4])

	case len(args) >= 3 && args[0] == "repo" && args[1] == "create":
		return create(state, args[2], args[3:])
	}

	return fail("unexpected call: gh %s", strings.Join(args, " "))
}

// view prints the requested fields of a repository that exists.
func view(state *ghstate.State, arg, fields string) int {
	repo := find(state, arg)

	// gh's own words, which sos reads as a missing repository.
	if repo == nil || !repo.Exists {
		fmt.Fprintf(os.Stderr, "GraphQL: Could not resolve to a Repository with the name '%s'. (repository)\n", arg)
		return 1
	}

	out := map[string]any{}

	for field := range strings.SplitSeq(fields, ",") {
		switch field {
		case "id":
			out[field] = repo.ID

		// The bare repository's path stands in for the https URL, so sos can push to it.
		case "url":
			out[field] = repo.Dir

		case "sshUrl":
			out[field] = repo.SSHURL()

		case "isPrivate":
			out[field] = repo.IsPrivate

		// Read from the bare repository, so it follows what sos pushed.
		case "isEmpty":
			empty, err := isEmpty(repo.Dir)

			if err != nil {
				return fail("reading %s: %v", repo.Dir, err)
			}

			out[field] = empty

		default:
			return fail("unexpected field %q in gh repo view", field)
		}
	}

	// One line with sorted keys, as gh prints when stdout is not a terminal.
	if err := json.MarshalWrite(os.Stdout, out, json.Deterministic(true)); err != nil {
		return fail("writing JSON: %v", err)
	}

	fmt.Println()

	return 0
}

// create makes a registered repository's bare repository, as gh repo create
// would make it on GitHub.
func create(state *ghstate.State, name string, flags []string) int {
	for _, flag := range flags {
		// Any other flag is a call sos must not make, like --push or --source.
		if !slices.Contains([]string{"--public", "--private", "--disable-issues", "--disable-wiki"}, flag) {
			return fail("unexpected flag %s in gh repo create", flag)
		}
	}

	private := slices.Contains(flags, "--private")

	// gh cannot ask for a visibility when it is not on a terminal.
	if slices.Contains(flags, "--public") == private {
		fmt.Fprintln(os.Stderr, "`--public`, `--private`, or `--internal` required when not running interactively")
		return 1
	}

	repo := find(state, name)

	// Only a repository the test registered has a place on disk to be created in.
	if repo == nil || repo.Name != name {
		return fail("gh repo create %s: register it with GitHub.AddMissing first", name)
	}

	// gh's own words for a name that is taken.
	if repo.Exists {
		fmt.Fprintln(os.Stderr, "GraphQL: Name already exists on this account (createRepository)")
		return 1
	}

	// Pin sha1 like the harness, since git refuses a push between object formats.
	out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", "--object-format=sha1", repo.Dir).CombinedOutput()

	if err != nil {
		return fail("creating %s: %v\n%s", repo.Dir, err, out)
	}

	repo.Exists = true
	repo.IsPrivate = private

	// gh prints only the new repository's URL when stdout is not a terminal.
	fmt.Println(repo.Dir)

	return 0
}

// find returns the repository arg names, by its owner/name, its URL or its SSH
// URL, or nil.
func find(state *ghstate.State, arg string) *ghstate.Repo {
	// By index, so the caller can change the repository in the state.
	for i := range state.Repos {
		repo := &state.Repos[i]

		if arg == repo.Name || arg == repo.Dir || arg == repo.SSHURL() {
			return repo
		}
	}

	return nil
}

// isEmpty reports whether a bare repository has no branch at all.
func isEmpty(dir string) (bool, error) {
	// With no branch at all, for-each-ref prints nothing.
	out, err := exec.Command("git", "--git-dir", dir, "for-each-ref", "--format=%(refname)", "refs/heads/").Output()

	return len(out) == 0, err
}

// fail reports a call the fake does not know, or a problem with the fake
// itself, with exit 2, which sos never reads as a missing repository.
func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "fake gh: %s\n", fmt.Sprintf(format, a...))
	return 2
}

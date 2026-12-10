package e2e

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/LeoManrique/semi-open-source/e2e/harness"
)

// mirrorName is the mirror most init tests pass, as an owner/name on GitHub.
const mirrorName = "leo/project"

// addMirror registers an empty public repository on the test's fake GitHub as
// name, so sos init finds it with gh, and returns it.
func addMirror(t *testing.T, repo *harness.Repo, name string) *harness.Bare {
	t.Helper()

	mirror := harness.NewBare(t)
	repo.GitHub.Add(name, mirror, harness.Public)

	return mirror
}

// The three tracked files arrive together. include and config.toml are what
// every later command reads; secret-allow is scaffolded so its own comments
// document a format nobody would guess.
func TestInit_CreatesScaffold(t *testing.T) {
	repo := harness.NewRepo(t)
	addMirror(t, repo, mirrorName)

	repo.SOS("init", "--mirror", mirrorName, "--name", "demo").Succeeds()

	// Each of the three tracked files must exist under .sos/.
	for _, name := range []string{"include", "config.toml", "secret-allow"} {
		assert.True(t, repo.Exists(".sos/"+name), "sos init did not create .sos/%s", name)
	}
}

// The include starts as a list of what you track at the top, commented out,
// so choosing what to publish is deleting # signs. A directory is listed once,
// with a trailing /, and .sos/ never, since nothing under it is published.
func TestInit_SeedsTheIncludeWithTopLevelEntries(t *testing.T) {
	repo := harness.NewRepo(t)
	addMirror(t, repo, mirrorName)
	repo.Write("README.md", "# Demo\n")
	// Two files under docs/, which still give one line.
	repo.Write("docs/guide.md", "How to use it.\n")
	repo.Write("docs/install.md", "How to install it.\n")
	// Tracked under .sos/ already, beside where init writes its own files.
	repo.Write(".sos/notes.md", "Notes.\n")
	// Staged is enough, since the seed reads the index.
	repo.Git("add", "README.md", "docs/", ".sos/notes.md")

	repo.SOS("init", "--mirror", mirrorName, "--name", "demo").Succeeds()

	// .sos/ would sort first, so its absence shows between the header and README.md.
	assert.Contains(t, repo.Read(".sos/include"), "# Uncommented lines are published.\n# /README.md\n# /docs/\n")
}

// With no --name, the public commit message is the mirror repository's own
// name, the part after the owner without ".git". It is public once the mirror
// exists, so init takes it without asking, even on a terminal.
func TestInit_TakesTheNameFromTheMirror(t *testing.T) {
	repo := harness.NewRepo(t)
	addMirror(t, repo, mirrorName)

	// Nothing typed, so a name question would wait until the deadline and fail the test.
	res := repo.SOSTerminal("", "init", "--mirror", mirrorName).Succeeds()

	// mirrorName is leo/project, so the name is project, and init prints it.
	assert.Contains(t, res.Stdout, "name:   project")
	assert.Contains(t, repo.Read(".sos/config.toml"), `name = "project"`)
}

// With no --branch and no private remote, init records the branch you are
// standing on, so the common case needs no flag.
func TestInit_RecordsCurrentBranchByDefault(t *testing.T) {
	repo := harness.NewRepo(t)
	addMirror(t, repo, mirrorName)

	repo.SOS("init", "--mirror", mirrorName, "--name", "demo").Succeeds()

	// NewRepo starts on main, and HEAD names it even before the first commit.
	assert.Contains(t, repo.Read(".sos/config.toml"), `branch = "main"`)
}

// Standing on a feature branch while the private remote's default is main is
// how a feature branch gets published by mistake, so init asks, with the
// remote's default as the answer Enter gives.
func TestInit_AsksForTheBranchWhenItDiffersFromTheRemotes(t *testing.T) {
	repo := harness.NewRepo(t)
	addMirror(t, repo, mirrorName)
	repo.Commit("first")
	// A private remote whose HEAD is main, since NewBare starts it on main.
	private := harness.NewBare(t)
	repo.Git("remote", "add", "origin", private.URL())
	repo.Git("push", "-q", "origin", "main")
	repo.Git("switch", "-q", "-c", "feature-x")

	res := repo.SOSTerminal("\n", "init", "--mirror", mirrorName, "--name", "demo").Succeeds()

	assert.Contains(t, res.Stderr, "Branch to publish, origin's default [main]")
	assert.Contains(t, repo.Read(".sos/config.toml"), `branch = "main"`)
}

// A person at a terminal who leaves out --mirror is asked for it, instead of
// being sent back to the flags. A URL typed in is written as given.
func TestInit_AsksForTheMirror(t *testing.T) {
	repo := harness.NewRepo(t)
	mirror := addMirror(t, repo, mirrorName)

	res := repo.SOSTerminal(mirror.URL()+"\n", "init", "--name", "demo").Succeeds()

	// The question goes to stderr, so stdout stays for results.
	assert.Contains(t, res.Stderr, "Public mirror name on GitHub")
	assert.Contains(t, repo.Read(".sos/config.toml"), fmt.Sprintf("mirror = %q", mirror.URL()))
}

// The suggestion is the mirror most people would create: the repository's
// directory name, bare, which means a repository under their own login. Enter
// takes it, and it is written as the URL gh reports for <login>/<directory>.
func TestInit_SuggestsTheMirrorFromLoginAndDirectory(t *testing.T) {
	repo := harness.NewRepo(t)
	// The fake GitHub's login is leo, and NewRepo names the directory.
	mirror := addMirror(t, repo, "leo/"+filepath.Base(repo.Dir))

	res := repo.SOSTerminal("\n", "init", "--name", "demo").Succeeds()

	// The bare directory name, since the login is implied.
	assert.Contains(t, res.Stderr, "["+filepath.Base(repo.Dir)+"]")
	// The fake reports the bare repository's path as the https URL, gh's default protocol.
	assert.Contains(t, repo.Read(".sos/config.toml"), fmt.Sprintf("mirror = %q", mirror.URL()))
}

// A clone named after the private repository would suggest it. GitHub calls
// it private, so init asks with no suggestion, refuses the private repository
// when it is typed anyway, and asks again until a public one is.
func TestInit_NeverSuggestsAPrivateMirror(t *testing.T) {
	repo := harness.NewRepo(t)
	// The private repository, under the name init would suggest: the fake's login and the directory.
	suggested := "leo/" + filepath.Base(repo.Dir)
	private := harness.NewBare(t)
	repo.GitHub.Add(suggested, private, harness.Private)
	mirror := addMirror(t, repo, mirrorName)

	// The private repository typed in, then the public mirror's name.
	res := repo.SOSTerminal(suggested+"\n"+mirrorName+"\n", "init", "--name", "demo").Succeeds()

	// No [suggestion] before the colon, so Enter alone could never pick the private repository.
	assert.Contains(t, res.Stderr, "Public mirror name on GitHub: ")
	assert.Contains(t, res.Stderr, "the mirror "+suggested+" is private on GitHub")
	assert.Contains(t, repo.Read(".sos/config.toml"), fmt.Sprintf("mirror = %q", mirror.URL()))
}

// createCall is the only gh repo create sos may run: public, with no issues
// or wiki, and never --push or --source, which would send the private
// history there.
var createCall = []string{"repo", "create", mirrorName, "--public", "--disable-issues", "--disable-wiki"}

// A mirror that does not exist yet is created after a yes, so the whole setup
// happens inside sos init. A bare name is a repository of your own, and the
// question names its owner before anything is created.
func TestInit_CreatesTheMirrorAfterYes(t *testing.T) {
	repo := harness.NewRepo(t)
	mirror := repo.GitHub.AddMissing(mirrorName)

	// mirrorName is leo/project and the fake's login is leo, so the bare name project, then yes to creating it.
	res := repo.SOSTerminal("project\ny\n", "init", "--name", "demo").Succeeds()

	assert.Contains(t, res.Stderr, "Create "+mirrorName+" on GitHub? [y/N]")
	assert.Contains(t, repo.GitHub.Calls(), createCall)
	// Created empty, and written as the URL gh reports once it exists.
	assert.True(t, mirror.IsEmpty(), "the created mirror holds commits")
	assert.Contains(t, repo.Read(".sos/config.toml"), fmt.Sprintf("mirror = %q", mirror.URL()))
}

// --create answers the question for a script, which has no terminal to be
// asked on.
func TestInit_CreateFlagCreatesTheMirror(t *testing.T) {
	repo := harness.NewRepo(t)
	mirror := repo.GitHub.AddMissing(mirrorName)

	repo.SOS("init", "--mirror", mirrorName, "--create", "--name", "demo").Succeeds()

	assert.Contains(t, repo.GitHub.Calls(), createCall)
	assert.Contains(t, repo.Read(".sos/config.toml"), fmt.Sprintf("mirror = %q", mirror.URL()))
}

package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/LeoManrique/semi-open-source/e2e/harness"
)

// initialized gives a test a repository wired to a fresh mirror by sos init,
// with the project named demo and the allowlist written but not committed.
// sos reads .sos/include from the commit it publishes, so each test commits
// it along with its own files.
func initialized(t *testing.T, allowlist string) (*harness.Repo, *harness.Bare) {
	t.Helper()
	repo := harness.NewRepo(t)
	mirror := addMirror(t, repo, "leo/demo")

	repo.SOS("init", "--mirror", mirror.URL(), "--name", "demo").Succeeds()
	// Not committed yet: each test commits it along with its own files.
	repo.Write(".sos/include", allowlist)
	return repo, mirror
}

// The first publish puts exactly one commit on the mirror: a root commit
// holding the allowed files and nothing else, named after the project, and
// authored and committed as the tip was. The excluded file's blob is not on
// the mirror at all, which is the claim sos makes: not that the mirror does
// not list the file, but that its bytes never crossed the wire.
func TestPublish_FirstPublishCreatesOneCommit(t *testing.T) {
	repo, mirror := initialized(t, "README.md\ndocs/\n")
	repo.Write("README.md", "# Demo\n")
	repo.Write("docs/guide.md", "How to use it.\n")
	repo.Write("secret.txt", "shh\n")
	repo.Commit("Add the first files")
	// The secret's blob hash, to look for on the mirror.
	secret := repo.Git("rev-parse", "HEAD:secret.txt")

	repo.SOS("publish").Succeeds()

	// A root commit, so the branch reaches exactly one commit.
	assert.Equal(t, "1", mirror.Git("rev-list", "--count", "refs/heads/main"), "commits on the mirror's branch")
	// Exactly the allowed files, and nothing from .sos/.
	assert.Equal(t, []string{"README.md", "docs/guide.md"}, mirror.Files("main"))
	// The secret's bytes never reached the mirror, not only its name.
	assert.False(t, mirror.HasObject(secret), "the excluded blob %s reached the mirror", secret)

	got := mirror.Git("log", "-1", "--date=raw", "--format=%P|%s|%an <%ae> %ad|%cn <%ce> %cd", "refs/heads/main")
	// No parent, the project name, and the fixture author at the clock's first tick.
	want := "|demo|Leo Manrique <leo@example.com> 1577836800 +0000|Leo Manrique <leo@example.com> 1577836800 +0000"
	assert.Equal(t, want, got, "the published commit's parents, subject, author and committer")
}

// Republishing replaces the mirror's commit rather than adding to it: the
// mirror always holds exactly one commit, the current state. A publish with
// nothing new pushes nothing, says so, and leaves the commit where it is.
func TestPublish_RepublishReplacesTheOnlyCommit(t *testing.T) {
	repo, mirror := initialized(t, "README.md\ndocs/\n")
	repo.Write("README.md", "# Demo\n")
	repo.Commit("first")
	repo.SOS("publish").Succeeds()
	first := mirror.Head("main")

	// A new included file, so the next publish has something new.
	repo.Write("docs/guide.md", "How to use it.\n")
	repo.Commit("Add a guide")
	repo.SOS("publish").Succeeds()

	second := mirror.Head("main")
	assert.NotEqual(t, first, second, "the second publish left the first commit on the mirror")
	// A root commit, so the branch reaches exactly one commit.
	assert.Equal(t, "1", mirror.Git("rev-list", "--count", "refs/heads/main"), "commits on the mirror's branch")
	// Exactly the allowed files, and nothing from .sos/.
	assert.Equal(t, []string{"README.md", "docs/guide.md"}, mirror.Files("main"))

	// Nothing committed since the last publish, so there is nothing to push.
	repo.SOS("publish").Succeeds().Says("Mirror is up to date.")

	assert.Equal(t, second, mirror.Head("main"), "a publish with nothing new moved the mirror")
}

// A remote that points at the mirror is one git push away from publishing the
// whole private history. sos refuses while it exists, names the setting, says
// how to remove it, and publishes nothing.
func TestPublish_RefusesWhenTheMirrorIsARemote(t *testing.T) {
	repo, mirror := initialized(t, "README.md\n")
	repo.Write("README.md", "# Demo\n")
	repo.Commit("first")
	// Point a remote at the mirror, with the URL exactly as sos init got it.
	repo.Git("remote", "add", "public", mirror.URL())

	// Exit 1 names the setting and the command that removes it.
	repo.SOS("publish").Refuses().
		Says("remote.public.url points at the public mirror").
		Says("git remote remove public")

	// The refusal comes before the push, so nothing reached the mirror.
	assert.True(t, mirror.IsEmpty(), "sos published with the mirror configured as a remote")
}

// A mirror that is the private repository under another URL passes step 1,
// which compares URLs as written, and a publish would replace its branch. sos
// asks GitHub instead, and refuses a mirror it calls private before anything
// is pushed.
func TestPublish_RefusesAPrivateMirror(t *testing.T) {
	repo, mirror := initialized(t, "README.md\n")
	// The private repository, which GitHub calls private.
	private := harness.NewBare(t)
	repo.GitHub.Add("leo/demo-src", private, harness.Private)
	// The mirror changed by hand to the private repository, as a config edited after init would be.
	config := strings.Replace(repo.Read(".sos/config.toml"), mirror.URL(), private.URL(), 1)
	repo.Write(".sos/config.toml", config)
	repo.Write("README.md", "# Demo\n")
	repo.Commit("first")

	// Exit 1 names the mirror, and asks for a public one rather than to make this one public.
	repo.SOS("publish").Refuses().
		Says("the mirror " + private.URL() + " is private on GitHub").
		Says("choose a public repository as the mirror")

	// The refusal comes before the push, so the private repository's branches are untouched.
	assert.True(t, private.IsEmpty(), "sos published over a private mirror")
}

// A publish reads the include committed at the tip, so a file taken out of it
// but not committed would still be pushed, while sos ls, reading the one on
// disk, no longer lists it. sos refuses until .sos/ is committed as it is on
// disk, and the mirror keeps what it had.
func TestPublish_RefusesAnUncommittedInclude(t *testing.T) {
	repo, mirror := initialized(t, "README.md\nnotes.md\n")
	repo.Write("README.md", "# Demo\n")
	repo.Write("notes.md", "Draft.\n")
	repo.Commit("first")
	repo.SOS("publish").Succeeds()
	first := mirror.Head("main")

	// A change to the file, so a publish would have something new to push.
	repo.Write("notes.md", "Still a draft.\n")
	repo.Commit("Edit the notes")
	// notes.md taken out of the include, and left uncommitted.
	repo.Write(".sos/include", "README.md\n")

	// Exit 2, a setup mistake, naming the file and what to commit.
	repo.SOS("publish").FailsUsage().
		Says(".sos/include has uncommitted changes: commit .sos/ first")

	// The refusal comes before the push, so the mirror still holds the first publish.
	assert.Equal(t, first, mirror.Head("main"), "sos published with an uncommitted include")
}

// The branch has a private remote but was never pushed to it, so no teammate
// could compute the commit about to be published. sos refuses before touching
// the mirror, and names the push that settles it.
func TestPublish_RefusesWhenBranchNotPushedToPrivateRemote(t *testing.T) {
	repo, mirror := initialized(t, "README.md\n")
	repo.Write("README.md", "# Demo\n")
	repo.Commit("first")
	// A private remote named origin, with nothing pushed to it yet.
	private := harness.NewBare(t)
	repo.Git("remote", "add", "origin", private.URL())

	// Exit 1 names the branch, the remote and the push that settles it.
	repo.SOS("publish").Refuses().
		Says("branch main is not on the private remote origin").
		Says("git push -u origin main")

	// The refusal comes before the push, so nothing reached the mirror.
	assert.True(t, mirror.IsEmpty(), "the refused publish still wrote to the mirror")
}

// sharedThenAhead gives repo a private remote named origin, which GitHub calls
// private, holding the branch's first commit, and then a second commit on top
// that only the clone has. It returns the remote and the tip it holds.
func sharedThenAhead(t *testing.T, repo *harness.Repo) (*harness.Bare, string) {
	t.Helper()

	private := harness.NewBare(t)
	repo.GitHub.Add("leo/demo-src", private, harness.Private)
	repo.Git("remote", "add", "origin", private.URL())

	repo.Write("README.md", "# Demo\n")
	pushed := repo.Commit("first")
	// Pushed once, as a shared branch is, so the next commit leaves the clone strictly ahead.
	repo.Git("push", "-q", "origin", "main")

	repo.Write("README.md", "# Demo, now with a second line\n")
	repo.Commit("Say more")

	return private, pushed
}

// After a commit, sos publish alone publishes: the branch is strictly ahead of
// a remote GitHub calls private and that is not the mirror, so sos pushes the
// branch there first, then publishes.
func TestPublish_PushesThePrivateBranchWhenAhead(t *testing.T) {
	repo, mirror := initialized(t, "README.md\n")
	private, _ := sharedThenAhead(t, repo)

	repo.SOS("publish").Succeeds().Says("Pushed main to origin")

	assert.Equal(t, repo.Git("rev-parse", "HEAD"), private.Head("main"), "the private remote's tip is not the local one")
	// The publish went on to the mirror.
	assert.Equal(t, []string{"README.md"}, mirror.Files("main"))
}

// detectableSecret is a real, detectable secret: it comes from gitleaks' test
// fixtures and matches Betterleaks' aws-access-token rule.
const detectableSecret = `aws_key = "AKIALALEMEL33243OLIA"`

// leaky is a Go file whose third line holds detectableSecret.
func leaky() string { return "package main\n\nconst " + detectableSecret + "\n" }

// A secret in a file sos is about to publish stops the publish before
// anything reaches the mirror. The refusal names the file, the line and the
// entry to review, and never the secret itself: printed into a CI log, it
// would leak there instead.
func TestPublish_RefusesDetectedSecret(t *testing.T) {
	// The allowlist includes config.go, so the file is published and scanned.
	repo, mirror := initialized(t, "config.go\n")
	repo.Write("config.go", leaky())
	repo.Commit("Add the config")

	// The 1-based line, then the entry to copy into .sos/secret-allow, which
	// names the file and the rule but not the line.
	res := repo.SOS("publish").Refuses().
		Says("config.go:3").
		Says("[config.go:aws-access-token]")

	// Neither stream may print the key, or a CI log would leak it.
	assert.NotContains(t, res.Stdout+res.Stderr, "AKIALALEMEL33243OLIA", "the refusal printed the secret")
	// The gates run before the push, so nothing reached the mirror.
	assert.True(t, mirror.IsEmpty(), "the refused publish still wrote to the mirror")
}

// A false alarm is let through by its entry, committed in .sos/secret-allow:
// a reviewed decision, tracked like any other change. Comments in the file
// record why.
func TestPublish_AllowlistedFingerprintPublishes(t *testing.T) {
	// The allowlist includes config.go, so the file is published and scanned.
	repo, mirror := initialized(t, "config.go\n")
	repo.Write("config.go", leaky())
	// The entry the refusal printed, under a comment on why it is safe.
	repo.Write(".sos/secret-allow", "# reviewed: a key from gitleaks' own fixtures\nconfig.go:aws-access-token\n")
	repo.Commit("Add the config")

	repo.SOS("publish").Succeeds()

	// The entry let the file through, and .sos/ itself is never published.
	assert.Equal(t, []string{"config.go"}, mirror.Files("main"))
}

// An entry names the file and the rule, never the line, so an edit above the
// key keeps it allowed: a fixture reviewed once stays reviewed, instead of
// refusing again each time a line moves.
func TestPublish_AllowedFileSurvivesAMovedLine(t *testing.T) {
	// The allowlist includes config.go, so the file is published and scanned.
	repo, mirror := initialized(t, "config.go\n")
	repo.Write("config.go", leaky())
	repo.Write(".sos/secret-allow", "config.go:aws-access-token\n")
	repo.Commit("Add the config")
	repo.SOS("publish").Succeeds()
	// Keep the first public commit, to prove the second publish replaced it.
	first := mirror.Head("main")

	// A comment above the file moves the key from line 3 to line 4.
	repo.Write("config.go", "// The demo's settings.\n"+leaky())
	repo.Commit("Document the config")

	repo.SOS("publish").Succeeds()

	// New content gives a new public commit, so the edit reached the mirror.
	assert.NotEqual(t, first, mirror.Head("main"), "the second publish did not reach the mirror")
}

// A submodule pointer names a commit in a repository the mirror's visitors
// cannot fetch, so the published tree would not check out. sos refuses it
// and names the path, and the mirror stays empty.
func TestPublish_RefusesSubmoduleInPublishedTree(t *testing.T) {
	// Include everything, so the pointer is in the published tree.
	repo, mirror := initialized(t, "*\n")
	repo.Write("README.md", "# Demo\n")
	// git never checks a pointer's commit exists, so the repo's own first one will do.
	pointee := repo.Commit("first")
	repo.AddGitlink("vendor/lib", pointee)
	repo.Commit("Add a submodule pointer")

	// A whole-file finding: the path, with no line and no fingerprint.
	repo.SOS("publish").Refuses().Says("vendor/lib: submodule pointer")

	// The gates run before the push, so nothing reached the mirror.
	assert.True(t, mirror.IsEmpty(), "the refused publish still wrote to the mirror")
}

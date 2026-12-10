package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/LeoManrique/semi-open-source/e2e/harness"
)

// Named so a test and the line of code that implements it read the same way.
// A bare true/false at a call site says nothing.
const (
	included = true
	excluded = false
)

// allowlist writes .sos/include and returns the repo.
func allowlist(t *testing.T, lines string) *harness.Repo {
	t.Helper()
	repo := harness.NewRepo(t)
	repo.Write(".sos/include", lines)
	return repo
}

// assertLs runs sos ls and checks the verdict for one path.
func assertLs(t *testing.T, repo *harness.Repo, path string, wantIncluded bool) {
	t.Helper()
	res := repo.SOS("ls", path).Succeeds()

	// sos ls prints the verdict first, "include" or "exclude".
	got := strings.HasPrefix(res.Stdout, "include")
	assert.Equal(t, wantIncluded, got, "sos ls %s printed %q", path, strings.TrimSpace(res.Stdout))
}

// The starting state of every repository: an allowlist that says nothing
// publishes nothing. If the default ran the other way, every other rule of
// the dialect would be decoration.
func TestLs_EmptyAllowlistExcludesEverything(t *testing.T) {
	repo := allowlist(t, "")
	assertLs(t, repo, "a.txt", excluded)
}

// The other half of the default: a literal name does publish the file it
// names. Fail-closed is only useful if there is still a way to open a door.
func TestLs_ExactRootFileIncluded(t *testing.T) {
	repo := allowlist(t, "README.md\n")
	assertLs(t, repo, "README.md", included)
}

// The everyday wildcard: "*" stands for any run of characters inside one path
// segment, so a file can be published by extension rather than by name.
func TestLs_StarMatchesWithinSegment(t *testing.T) {
	repo := allowlist(t, "*.md\n")
	assertLs(t, repo, "a.md", included)
}

// "**" is not a single level with a longer name. The recursion has to keep
// swallowing segments until the rest of the pattern fits, however far down
// the file turns out to be.
func TestLs_DoubleStarMatchesManyDirectories(t *testing.T) {
	repo := allowlist(t, "docs/**/a.md\n")
	// Three directories between docs and a.md, more than one * could cover.
	assertLs(t, repo, "docs/x/y/z/a.md", included)
}

// A trailing slash publishes a whole subtree, not just its immediate
// children: the pattern matches the ancestor "docs", never the file itself.
// Without this every file in the tree would need a line of its own.
func TestLs_DirectoryPatternIncludesNestedFile(t *testing.T) {
	repo := allowlist(t, "docs/\n")
	// Two levels below docs, so only the ancestor docs can match.
	assertLs(t, repo, "docs/a/b.md", included)
}

// "!" carves an exception out of a directory published wholesale: the
// everyday way to keep one secret inside an otherwise public tree. If it did
// not beat the broader line above it, the file would ship.
func TestLs_NegationExcludesPreviouslyIncluded(t *testing.T) {
	// docs/ includes the file first, then the ! line below it excludes it again.
	repo := allowlist(t, "docs/\n!docs/secret.md\n")
	assertLs(t, repo, "docs/secret.md", excluded)
}

// With no path, ls answers what the next publish would push: everything the
// mirror would hold, and nothing after it, since the verdict is sos check's.
// Nothing outside the allowlist may show up in it.
func TestLs_ListsEveryPublishedFile(t *testing.T) {
	repo, _ := initialized(t, "docs/\n")
	repo.Write("docs/a.md", "A\n")
	repo.Write("docs/b/c.md", "C\n")
	// Outside the allowlist, so it must never show up.
	repo.Write("secret.txt", "shh\n")
	repo.Commit("first")

	// No publish first: ls never asks the mirror.
	res := repo.SOS("ls").Succeeds()

	// The heading with the count, both files under docs/, sorted, the nested
	// one included, and nothing else.
	assert.Regexp(t, `^The next publish would push 2 files:\n  docs/a\.md\n  docs/b/c\.md\n$`, res.Stdout)
}

// Trying an include needs no commit: with no path, ls filters the tip's files
// through .sos/include as it is on disk. check and publish refuse until it is
// committed, so the list is what a publish pushes once it is.
func TestLs_PreviewsTheUncommittedInclude(t *testing.T) {
	repo := harness.NewRepo(t)
	repo.Write("docs/a.md", "A\n")
	// Outside the include, so it must never show up.
	repo.Write("secret.txt", "shh\n")
	// Committed before init, so nothing under .sos/ is.
	repo.Commit("first")
	addMirror(t, repo, mirrorName)
	repo.SOS("init", "--mirror", mirrorName, "--name", "demo").Succeeds()
	// In place of the seeded include, and left uncommitted like the rest of .sos/.
	repo.Write(".sos/include", "docs/\n")

	res := repo.SOS("ls").Succeeds()

	// The file the include on disk lets through, counted as one, and nothing else.
	assert.Regexp(t, `^The next publish would push 1 file:\n  docs/a\.md\n$`, res.Stdout)
}

// Right after init, every line of the seeded include is commented out, so the
// next publish would push nothing. ls still reads as a listing and says so.
func TestLs_SaysWhenNothingWouldBePushed(t *testing.T) {
	repo := harness.NewRepo(t)
	repo.Write("README.md", "# Demo\n")
	// Committed before init, so nothing under .sos/ is.
	repo.Commit("first")
	addMirror(t, repo, mirrorName)
	repo.SOS("init", "--mirror", mirrorName, "--name", "demo").Succeeds()

	res := repo.SOS("ls").Succeeds()

	// The include as init seeded it, with /README.md commented out, so no file and nothing else.
	assert.Regexp(t, `^The next publish would push no files\.\n$`, res.Stdout)
}

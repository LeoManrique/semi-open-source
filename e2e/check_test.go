package e2e

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

// sos check runs every step a publish runs and pushes nothing: a clean
// repository passes with exit 0, and the mirror stays empty.
func TestCheck_CleanRepositoryExitsZero(t *testing.T) {
	repo, mirror := initialized(t, "README.md\n")
	repo.Write("README.md", "# Demo\n")
	repo.Commit("first")

	repo.SOS("check").Succeeds().Says("No problems found")

	// check reads the mirror but never writes to it.
	assert.True(t, mirror.IsEmpty(), "sos check wrote to the mirror")
}

// The preview a user reads before publishing: the next publish would add
// exactly one file, and the listing names it and nothing the mirror already
// has, then the verdict. Looking is free: the mirror is where it was.
func TestCheck_ListsWhatThePublishWouldChange(t *testing.T) {
	repo, mirror := initialized(t, "README.md\ndocs/\n")
	repo.Write("README.md", "# Demo\n")
	repo.Commit("first")
	// Publish first, so the mirror already holds README.md.
	repo.SOS("publish").Succeeds()
	// Keep the mirror's commit, to prove check leaves it where it was.
	published := mirror.Head("main")

	repo.Write("docs/guide.md", "How to use it.\n")
	repo.Commit("Add a guide")

	res := repo.SOS("check").Succeeds()

	// Only the new file is listed, since README.md is already on the mirror,
	// then the verdict naming the public commit's short hash.
	want := `^The next publish to ` + regexp.QuoteMeta(mirror.URL()) + ` \(main\) would change:\n` +
		`  \+ docs/guide\.md\n` +
		`No problems found in [0-9a-f]{8}, the public commit of main\.\n$`
	assert.Regexp(t, want, res.Stdout)
	assert.Equal(t, published, mirror.Head("main"), "sos check moved the mirror")
}

// check runs the guards a publish runs and says the publish would push the
// private branch, but pushes nothing: the private remote and the mirror are
// where they were.
func TestCheck_ReportsThePrivatePushWithoutMakingIt(t *testing.T) {
	repo, mirror := initialized(t, "README.md\n")
	private, pushed := sharedThenAhead(t, repo)

	repo.SOS("check").Succeeds().Says("The publish would push main to origin first.")

	assert.Equal(t, pushed, private.Head("main"), "sos check pushed the private branch")
	assert.True(t, mirror.IsEmpty(), "sos check wrote to the mirror")
}

// What an entry lets through stays visible: check lists the allowed finding
// with its line, the rule's description and the entry, and still passes,
// since the entry is a reviewed decision.
func TestCheck_ListsAllowedFindings(t *testing.T) {
	// The allowlist includes config.go, so the file is published and scanned.
	repo, mirror := initialized(t, "config.go\n")
	repo.Write("config.go", leaky())
	repo.Write(".sos/secret-allow", "config.go:aws-access-token\n")
	repo.Commit("Add the config")

	res := repo.SOS("check").Succeeds()

	// The file the publish would add, then the allowed finding under its own
	// heading, then the verdict. No ; in the description, since a reviewed
	// finding has no hint left to give.
	want := `^The next publish to ` + regexp.QuoteMeta(mirror.URL()) + ` \(main\) would change:\n` +
		`  \+ config\.go\n` +
		`Allowed by \.sos/secret-allow:\n` +
		`  config\.go:3: [^;\n]+ \[config\.go:aws-access-token\]\n` +
		`No problems found in [0-9a-f]{8}, the public commit of main\.\n$`
	assert.Regexp(t, want, res.Stdout)
}

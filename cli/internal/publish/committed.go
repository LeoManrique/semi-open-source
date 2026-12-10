package publish

import (
	"fmt"

	"github.com/LeoManrique/semi-open-source/cli/internal/config"
	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
	"github.com/LeoManrique/semi-open-source/cli/internal/snapshot"
)

// RequireSOSCommitted fails while .sos/ in the working tree differs from the
// one committed at branch's tip. A publish reads .sos/ from the tip, so an
// edit left uncommitted would be silently ignored, and sos ls, which reads
// the working tree, would list something other than what gets pushed.
func RequireSOSCommitted(repo *gitx.Repo, branch string) error {
	tip, err := snapshot.Tip(repo, branch)

	if err != nil {
		return err
	}

	changed, err := config.Uncommitted(repo, tip)

	if err != nil {
		return err
	}

	// Not a refusal: like a .sos/ never committed, it is a setup mistake, so it exits 2.
	if changed != "" {
		return fmt.Errorf("%s has uncommitted changes: commit %s/ first", changed, config.Dir)
	}

	return nil
}

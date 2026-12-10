package publish

import (
	"fmt"

	"github.com/LeoManrique/semi-open-source/cli/internal/github"
	"github.com/LeoManrique/semi-open-source/cli/internal/refuse"
)

// RequirePublic refuses a mirror GitHub calls private. A private mirror could
// be the private repository under another name, which no comparison of URLs
// catches, and a publish would replace its branch. info is what gh said about
// mirror, so init, which has already viewed it, asks gh only once.
func RequirePublic(info *github.Repo, mirror string) error {
	if !info.IsPrivate {
		return nil
	}

	// Never suggest making it public, since the mirror could be the private repository.
	return refuse.New(
		fmt.Sprintf("the mirror %s is private on GitHub", mirror),
		"choose a public repository as the mirror",
	)
}

// RequirePublicMirror asks gh about mirror, and refuses it when GitHub cannot
// find it or calls it private. A gh that fails, or is missing, comes back as
// it is, an environment error, so nothing is pushed.
func RequirePublicMirror(mirror string) error {
	info, found, err := github.View(mirror)

	if err != nil {
		return err
	}

	// sos cannot tell whether a mirror it cannot find is private, so it refuses.
	if !found {
		return refuse.New(
			fmt.Sprintf("gh cannot find the mirror %s on GitHub", mirror),
			"choose a public repository as the mirror",
		)
	}

	return RequirePublic(info, mirror)
}

package publish

import (
	"fmt"
	"strings"

	"github.com/LeoManrique/semi-open-source/cli/internal/github"
	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
)

// SafeToPush tells whether sos may push the branch to the private remote by
// itself, which it may only when it can prove the remote is private and is
// not the mirror. It returns why not, or "" when every guard holds:
//
//   - G1: the remote has one URL, the same to fetch and to push;
//   - G2: GitHub says that URL is private;
//   - G3: its id differs from the mirror's.
//
// A guard that cannot tell gives a reason too, a missing gh included, so the
// push is refused rather than risked. err is a local git failure.
func SafeToPush(repo *gitx.Repo, remote, mirror string) (reason string, err error) {
	// G1: a push goes to every URL a remote lists, while G2 and G3 check one.
	fetchURLs, err := repo.Run("remote", "get-url", "--all", remote)
	if err != nil {
		return "", err
	}

	// --push lists where a push goes, pushurl and pushInsteadOf applied.
	pushURLs, err := repo.Run("remote", "get-url", "--push", "--all", remote)
	if err != nil {
		return "", err
	}

	// git prints one URL per line, so a single line, the same both ways, is one URL each and equal.
	if strings.Contains(fetchURLs, "\n") || fetchURLs != pushURLs {
		return fmt.Sprintf("the remote %s must have exactly one URL, the same to fetch and to push", remote), nil
	}

	// Past G1, the one URL every push goes to.
	url := fetchURLs

	// G2: what GitHub knows about that URL.
	private, reason := viewOrReason("the private remote", url)
	if reason != "" {
		return reason, nil
	}
	if !private.IsPrivate {
		return fmt.Sprintf("%s is not private on GitHub", url), nil
	}

	// G3: the mirror under another URL has the same id, whatever the URL says.
	public, reason := viewOrReason("the mirror", mirror)
	if reason != "" {
		return reason, nil
	}
	if private.ID == public.ID {
		return fmt.Sprintf("the remote %s is the mirror under another URL", remote), nil
	}

	return "", nil
}

// viewOrReason asks gh about url, which the reason names as what. A gh that
// fails or finds nothing gives a reason instead of the repository, since a
// guard that cannot tell refuses.
func viewOrReason(what, url string) (*github.Repo, string) {
	repo, found, err := github.View(url)

	// A gh that fails, a missing one included, cannot tell, so it refuses instead of failing sos.
	if err != nil {
		return nil, fmt.Sprintf("gh could not read %s %s: %v", what, url, err)
	}
	if !found {
		return nil, fmt.Sprintf("gh cannot find %s %s on GitHub", what, url)
	}

	return repo, ""
}

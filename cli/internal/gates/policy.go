package gates

import (
	"path"
	"strings"

	"github.com/LeoManrique/semi-open-source/cli/internal/config"
	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
)

// secretAllowPath is where the reviewed fingerprints live inside every
// commit.
var secretAllowPath = path.Join(config.Dir, config.SecretAllow)

// allowedAt reads the fingerprints .sos/secret-allow lists as committed in
// commit, as a set. A commit without the file allows nothing.
func allowedAt(repo *gitx.Repo, commit string) (map[string]bool, error) {
	// Read from the commit, not the working tree, so every clone decides the same way.
	content, found, err := repo.ReadFileAt(commit, secretAllowPath)

	if err != nil {
		return nil, err
	}

	allowed := map[string]bool{}
	// No file in that commit, so nothing is let through.
	if !found {
		return allowed, nil
	}

	for raw := range strings.Lines(string(content)) {
		// Drop the newline strings.Lines leaves on, and any \r or stray spaces.
		line := strings.TrimSpace(raw)

		// Ignore blank lines and # comments.
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		allowed[line] = true
	}
	return allowed, nil
}

// splitAllowed sorts the findings into those that block the publish and those
// an entry in allowed lets through. A finding with no fingerprint always
// blocks: allowed never holds "".
func splitAllowed(found []Finding, allowed map[string]bool) (blocking, letThrough []Finding) {
	for _, f := range found {
		// allowed never holds "", so a finding with no fingerprint always blocks.
		if allowed[f.Fingerprint] {
			letThrough = append(letThrough, f)
		} else {
			blocking = append(blocking, f)
		}
	}
	return blocking, letThrough
}

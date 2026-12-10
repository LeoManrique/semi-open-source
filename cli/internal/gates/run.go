package gates

import (
	"fmt"

	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
	"github.com/LeoManrique/semi-open-source/cli/internal/refuse"
	"github.com/LeoManrique/semi-open-source/cli/internal/snapshot"
)

// Run inspects the public commit before it is pushed. It returns the findings
// .sos/secret-allow let through, and a refusal listing everything that must
// not be published, or nil when there is none. The findings come back with a
// refusal too, so a caller can list them either way.
func Run(repo *gitx.Repo, public *snapshot.Public) ([]Finding, error) {
	blocking, letThrough, err := inspect(repo, public)

	if err != nil {
		return nil, err
	}

	// Nothing blocks, so the publish goes on.
	if len(blocking) == 0 {
		return letThrough, nil
	}

	var details []string

	for _, f := range blocking {
		details = append(details, f.String())
	}

	// A refusal, so main exits 1 and prints one line per finding.
	return letThrough, refuse.New(fmt.Sprintf("%d problem(s) would be published", len(blocking)), details...)
}

// inspect collects every finding in the public commit, and returns those that
// block the publish, then those .sos/secret-allow lets through.
func inspect(repo *gitx.Repo, public *snapshot.Public) ([]Finding, []Finding, error) {
	// The fingerprints as committed at the tip, the commit being published.
	allowed, err := allowedAt(repo, public.Tip)

	if err != nil {
		return nil, nil, err
	}

	// One scanner for every file, so its rules compile once.
	scan, err := newScanner()

	if err != nil {
		return nil, nil, err
	}

	// The message is published too, so it is scanned like any file.
	found, err := scan.message(public.Message)

	if err != nil {
		return nil, nil, err
	}

	for _, p := range public.Files.Paths() {
		entry := public.Files[p]
		// A submodule pointer names a commit, not a blob, and has no content.
		var content []byte
		if entry.Type() == "blob" {
			// Read from the object database by hash, never from the working tree.
			content, err = repo.ReadBlob(entry.Hash)

			if err != nil {
				return nil, nil, err
			}
		}
		// Every entry goes through checkEntry, submodule pointers included.
		found = append(found, checkEntry(p, entry, content)...)

		// A pointer's nil content holds no secret, so scanning it finds nothing.
		batch, err := scan.file(p, content)
		if err != nil {
			return nil, nil, err
		}
		found = append(found, batch...)
	}

	blocking, letThrough := splitAllowed(found, allowed)
	return blocking, letThrough, nil
}

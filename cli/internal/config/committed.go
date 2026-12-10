package config

import (
	"bytes"
	"path"

	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
)

// Uncommitted returns the tree path of the first of sos's files whose copy in
// the working tree is not, byte for byte, the one committed at tip, a resolved
// commit hash, or "" when all of them match. A file on one side only counts
// as changed, and one missing on both sides matches.
func Uncommitted(repo *gitx.Repo, tip string) (string, error) {
	// The three files that shape a publish, in the order a refusal names them.
	for _, name := range []string{Include, File, SecretAllow} {
		// Git tree paths use / on every OS, so use path.Join.
		treePath := path.Join(Dir, name)

		onDisk, onDiskFound, err := ReadWorking(repo.Dir, name)

		if err != nil {
			return "", err
		}

		committed, committedFound, err := repo.ReadFileAt(tip, treePath)

		if err != nil {
			return "", err
		}

		// Two missing copies are both nil, so bytes.Equal already counts them as the same.
		if onDiskFound != committedFound || !bytes.Equal(onDisk, committed) {
			return treePath, nil
		}
	}
	return "", nil
}

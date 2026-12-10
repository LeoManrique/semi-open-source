package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// MakeTree writes a tree object from one directory's entries and returns its
// hash. Only the final element of each entry's Path is used; git canonicalizes
// the ordering, so entries may be passed in any order.
func (r *Repo) MakeTree(entries []TreeEntry) (string, error) {
	// No entries means the empty tree, which every repository already has.
	if len(entries) == 0 {
		return EmptyTree, nil
	}

	var in bytes.Buffer
	for _, e := range entries {
		// One mktree -z record per entry. mktree wants names, not full paths.
		fmt.Fprintf(&in, "%s %s %s\t%s\x00", e.Mode, e.Type, e.Hash, path.Base(e.Path))
	}

	out, err := r.exec(context.Background(), in.Bytes(), nil, "mktree", "-z")

	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// MakeCommit writes a root commit (no parents) and returns its hash. The
// message is stored verbatim, and author is also the committer, date
// included. Identities and dates are pinned through the environment and
// i18n.commitEncoding through exec's pinnedConfig, so neither the user's
// environment nor the repository's git config can influence the result,
// which is what makes the commit the same on every machine.
func (r *Repo) MakeCommit(tree, message string, author Identity) (string, error) {
	env := []string{
		"GIT_AUTHOR_NAME=" + author.Name,
		"GIT_AUTHOR_EMAIL=" + author.Email,
		"GIT_AUTHOR_DATE=" + author.Date,
		"GIT_COMMITTER_NAME=" + author.Name,
		"GIT_COMMITTER_EMAIL=" + author.Email,
		"GIT_COMMITTER_DATE=" + author.Date,
	}

	out, err := r.exec(context.Background(), []byte(message), env, "commit-tree", tree)

	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// UpdateRef points a ref at a commit, creating it if needed.
func (r *Repo) UpdateRef(ref, hash string) error {
	_, err := r.Run("update-ref", ref, hash)

	return err
}

// RemoteHead asks a remote what its branch points at, without downloading
// anything, under the deadline. found is false when the remote has no such
// branch, including the case of a brand-new empty repository.
func (r *Repo) RemoteHead(remote, branch string) (hash string, found bool, err error) {
	out, err := r.runOnline("ls-remote", remote, "refs/heads/"+branch)

	// A failed ls-remote is a remote that could not be asked, so callers can tell it from a local failure.
	if err != nil {
		return "", false, &UnreachableError{Remote: remote, Err: err}
	}

	if out == "" {
		return "", false, nil
	}

	// ls-remote prints the hash, a tab, then the ref name.
	hash, _, _ = strings.Cut(out, "\t")

	return hash, true, nil
}

// RemoteDefaultBranch asks a remote which branch its HEAD names, the branch a
// clone checks out, under the deadline. found is false when HEAD names no
// branch, as on an empty remote, which has nothing to compare with.
func (r *Repo) RemoteDefaultBranch(remote string) (branch string, found bool, err error) {
	// --symref adds a "ref: refs/heads/<branch>\tHEAD" line before HEAD's hash.
	out, err := r.runOnline("ls-remote", "--symref", remote, "HEAD")
	// A failed ls-remote is a remote that could not be asked, so callers can tell it from a local failure.
	if err != nil {
		return "", false, &UnreachableError{Remote: remote, Err: err}
	}

	for line := range strings.SplitSeq(out, "\n") {
		symref, ok := strings.CutPrefix(line, "ref: ")
		if !ok {
			continue
		}
		// The tab separates the ref HEAD points at from the name HEAD.
		target, name, _ := strings.Cut(symref, "\t")
		if name != "HEAD" {
			continue
		}

		// A HEAD pointing outside refs/heads/ names no branch, so that one is not found.
		branch, found := strings.CutPrefix(target, "refs/heads/")
		if !found {
			continue
		}
		return branch, true, nil
	}

	// No ref: line means HEAD is detached, or the remote is empty and sends nothing.
	return "", false, nil
}

// Contains reports whether ancestor is reachable from descendant.
func (r *Repo) Contains(ancestor, descendant string) (bool, error) {
	_, err := r.Run("merge-base", "--is-ancestor", ancestor, descendant)

	if err == nil {
		return true, nil
	}

	// Exit 1 means "not an ancestor". That's an answer, not a failure.
	if exError, ok := errors.AsType[*Error](err); ok && exError.ExitCode == 1 {
		return false, nil
	}

	return false, err
}

// transferLimits fails an HTTPS fetch or push that moves less than 1 byte a
// second for 20 seconds, while a slow one goes on. A transfer has no deadline,
// since a first push of a large tree can take minutes. SSH leaves a stall to
// the SSH client's own settings.
var transferLimits = []string{"-c", "http.lowSpeedLimit=1", "-c", "http.lowSpeedTime=20"}

// Fetch downloads a remote ref into a local ref. A refspec starting with +
// lets the local ref move to an unrelated commit.
func (r *Repo) Fetch(remote, refspec string) error {
	// --no-tags fetches only the ref asked for, never the remote's tags.
	_, err := r.Run(
		append(slices.Clone(transferLimits),
			"fetch", "--no-tags", remote, refspec)...,
	)

	// A failed fetch is a remote that could not send its objects, so callers can tell it from a local failure.
	if err != nil {
		return &UnreachableError{Remote: remote, Err: err}
	}

	return nil
}

// Push sends src, a local ref or a commit hash, to the remote's branch.
// oldTip is the hash the remote branch must still hold for the push to
// replace it. An empty oldTip means the branch does not exist yet, and the
// push is a plain one, which git refuses if someone created it meanwhile.
func (r *Repo) Push(remote, src, branch, oldTip string) error {
	// The limits go before push, since -c is an option of git itself.
	args := slices.Clone(transferLimits)
	args = append(args, "push")

	// Replace the remote branch only if it still points at oldTip.
	if oldTip != "" {
		args = append(args, "--force-with-lease=refs/heads/"+branch+":"+oldTip)
	}

	// Use the full ref name so git never confuses a branch with a tag.
	args = append(args, remote, src+":"+"refs/heads/"+branch)

	_, err := r.Run(args...)

	return err
}

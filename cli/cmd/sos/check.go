package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/LeoManrique/semi-open-source/cli/internal/config"
	"github.com/LeoManrique/semi-open-source/cli/internal/gates"
	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
	"github.com/LeoManrique/semi-open-source/cli/internal/publish"
	"github.com/LeoManrique/semi-open-source/cli/internal/snapshot"
)

// fetchedRef is where check fetches the mirror's commit to, in the private
// repository, to read its files.
const fetchedRef = "refs/sos/fetched"

func cmdCheck(args []string) error {
	// No flags at all, so any flag is a usage error rather than ignored.
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	// Flag errors and help go to stderr, keeping stdout for results.
	flags.SetOutput(os.Stderr)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, "usage: sos check") }
	if err := flags.Parse(args); err != nil {
		return err
	}
	// Parse stops at the first non-flag word, so refuse it instead of ignoring it.
	if flags.NArg() > 0 {
		flags.Usage()
		return fmt.Errorf("check takes no arguments, got %q", flags.Arg(0))
	}

	repo, cfg, err := openInitialized()

	if err != nil {
		return err
	}

	// Step 1, as in a publish.
	if err := publish.RequireMirrorNotAPushTarget(repo, cfg.Mirror); err != nil {
		return err
	}

	// Before anything asks the network, so an uncommitted .sos/ costs no gh call.
	err = publish.RequireSOSCommitted(repo, cfg.Branch)

	if err != nil {
		return err
	}

	// Only GitHub can tell the mirror is the private repository under another name, so a private one refuses.
	err = publish.RequirePublicMirror(cfg.Mirror)

	if err != nil {
		return err
	}

	// The same commit publish would push, so the listing can't differ from it.
	public, err := snapshot.Build(repo, cfg.Branch)

	if err != nil {
		return err
	}

	before, err := mirrorTree(repo, cfg)

	// A remote that does not answer is named once, as gitx reports it.
	if err != nil {
		return unreachable(err)
	}

	// The listing prints first, since a refusal returns before anything prints.
	printChanges(cfg, before, public.Files)

	// A refusal reaches main as it is, so check exits 1, the code CI relies on.
	if err := runGates(repo, public); err != nil {
		return err
	}

	// Step 3: the branch tip must be the private remote's tip, or a push the
	// guards allow, as a publish asks.
	push, err := publish.RequirePrivateRemoteTip(repo, cfg.Branch, cfg.Mirror)

	// A refusal still exits 1, and a remote that does not answer is named once.
	if err != nil {
		return unreachable(err)
	}

	// A publish would push the branch before the mirror, so say so, and push nothing.
	if push != nil {
		fmt.Printf("The publish would push %s to %s first.\n", push.Branch, push.Remote)
	}

	printNoProblems(public, cfg.Branch)
	return nil
}

// printNoProblems is the verdict check prints when the gates pass.
func printNoProblems(public *snapshot.Public, branch string) {
	fmt.Printf("No problems found in %s, the public commit of %s.\n", public.Commit[:8], branch)
}

// runGates runs the gates over the public commit for check, listing what
// .sos/secret-allow let through before the verdict or the refusal.
func runGates(repo *gitx.Repo, public *snapshot.Public) error {
	letThrough, err := gates.Run(repo, public)

	// No heading over an empty list. A refusal brings the list too, so it prints either way.
	if len(letThrough) > 0 {
		fmt.Println("Allowed by .sos/secret-allow:")

		for _, f := range letThrough {
			fmt.Printf("  %s\n", f.Allowed())
		}
	}
	return err
}

// mirrorTree reads the files of the commit the mirror's branch holds,
// fetching it into fetchedRef. A mirror without the branch holds nothing.
func mirrorTree(repo *gitx.Repo, cfg *config.Config) (snapshot.Tree, error) {
	// Ask for the branch tip first, which downloads nothing.
	_, found, err := repo.RemoteHead(cfg.Mirror, cfg.Branch)

	if err != nil {
		return nil, err
	}

	// No branch on the mirror yet, so every file will be an addition.
	if !found {
		return snapshot.Tree{}, nil
	}

	// + forces the ref, since each publish replaces the mirror's commit.
	refspec := "+refs/heads/" + cfg.Branch + ":" + fetchedRef

	// Fetch into its own ref, so refs/sos/mirror keeps this clone's last publish.
	if err := repo.Fetch(cfg.Mirror, refspec); err != nil {
		return nil, err
	}
	return snapshot.TreeAt(repo, fetchedRef)
}

// printChanges lists the files the next publish would add, modify or remove
// on the mirror.
func printChanges(cfg *config.Config, before, after snapshot.Tree) {
	added, modified, removed := snapshot.Diff(before, after)

	// Nothing would change, so say so instead of printing an empty list.
	if len(added)+len(modified)+len(removed) == 0 {
		fmt.Println("No published file would change.")
		return
	}

	fmt.Printf("The next publish to %s (%s) would change:\n", cfg.Mirror, cfg.Branch)
	for _, p := range added {
		fmt.Printf("  + %s\n", p)
	}
	for _, p := range modified {
		fmt.Printf("  ~ %s\n", p)
	}
	for _, p := range removed {
		fmt.Printf("  - %s\n", p)
	}
}

// unreachable returns an error that is a remote not answering without the
// wraps around it, and any other error, a refusal included, as it is.
func unreachable(err error) error {
	u, ok := errors.AsType[*gitx.UnreachableError](err)

	// Not a remote that failed, so nothing to strip.
	if !ok {
		return err
	}

	// The wraps around u would name the remote twice. Not a refusal, so main exits 2.
	return u
}

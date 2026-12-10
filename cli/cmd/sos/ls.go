package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/LeoManrique/semi-open-source/cli/internal/config"
	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
	"github.com/LeoManrique/semi-open-source/cli/internal/matcher"
	"github.com/LeoManrique/semi-open-source/cli/internal/refuse"
	"github.com/LeoManrique/semi-open-source/cli/internal/snapshot"
)

// loadWorkingAllowlist reads .sos/include from the working tree.
func loadWorkingAllowlist(repo *gitx.Repo) (*matcher.Matcher, error) {
	content, found, err := config.ReadWorking(repo.Dir, config.Include)

	if err != nil {
		return nil, err
	}

	// No allowlist yet, so say that instead of a raw file-not-found error.
	if !found {
		return nil, fmt.Errorf("no %s in this repository", config.IncludePath)
	}

	m, err := matcher.Parse(content)

	if err != nil {
		// A line sos can't read is a refusal, so the run stops with exit 1.
		return nil, refuse.New(err.Error())
	}
	return m, nil
}

// normalizePath turns user input into a git tree path: no ./, no leading /.
func normalizePath(p string) string {
	// Use / on every OS and clean up ./, .. and extra slashes.
	p = path.Clean(filepath.ToSlash(p))
	// Tree paths never start with /, so /a.txt is the same as a.txt.
	return strings.TrimPrefix(p, "/")
}

func cmdLs(args []string) error {
	// Not named fs, which would hide the io/fs import.
	flags := flag.NewFlagSet("ls", flag.ContinueOnError)

	// Flag errors and help go to stderr, keeping stdout for results.
	flags.SetOutput(os.Stderr)

	flags.Usage = func() {
		fmt.Fprintln(os.Stderr,
			"usage: sos ls [<path>...]\n\n"+
				"Both forms read .sos/include in the working tree, so a change shows before it is committed.\n"+
				"Without paths, list every file the next publish would push with it.\n"+
				"With paths, evaluate each against it.")
	}

	if err := flags.Parse(args); err != nil {
		return err
	}

	// No path asks about the next publish.
	if flags.NArg() == 0 {
		return lsPublished()
	}
	return lsPaths(flags.Args())
}

// lsPaths prints whether each path is published under the working tree's
// include, and the line that decided it.
func lsPaths(paths []string) error {
	repo, err := gitx.Open(".")

	if err != nil {
		return err
	}

	m, err := loadWorkingAllowlist(repo)

	if err != nil {
		return err
	}

	for _, arg := range paths {
		p := normalizePath(arg)

		// A path outside the repo has no verdict, so it's a usage error.
		if !fs.ValidPath(p) || p == "." {
			return fmt.Errorf("%s is not a path inside the repository", arg)
		}

		d := m.Decide(p)

		// Every path starts excluded until the allowlist includes it.
		verdict := "exclude"

		if d.Included {
			verdict = "include"
		}

		// Line is 0 when no pattern matched, so start with that reason.
		reason := "(no pattern matched)"

		// Name the deciding line as file:line, so an editor can jump to it.
		if d.Line > 0 {
			reason = fmt.Sprintf("%s:%d: %s", config.IncludePath, d.Line, d.Pattern)
		}

		// Pad the verdict to 8 columns so the paths line up, and a tab puts
		// the reason in a column of its own.
		fmt.Printf("%-8s %s\t%s\n", verdict, p, reason)
	}
	return nil
}

// lsPublished lists every file the next publish would push, with the include
// as it is in the working tree. It runs no checks, which are sos check's job.
func lsPublished() error {
	repo, cfg, err := openInitialized()

	if err != nil {
		return err
	}

	tip, err := snapshot.Tip(repo, cfg.Branch)

	if err != nil {
		return err
	}

	// The include on disk, so a change shows before it is committed.
	m, err := loadWorkingAllowlist(repo)

	if err != nil {
		return err
	}

	// Only the files, since a list needs no public commit.
	files, err := snapshot.FilteredTree(repo, tip, m)

	if err != nil {
		return err
	}

	printListing(files)
	return nil
}

// printListing prints a heading with the number of files the next publish
// would push, then each one indented, as check lists its changes. An empty
// list still gets its line, so ls never prints nothing.
func printListing(files snapshot.Tree) {
	paths := files.Paths()

	// An empty publish is not refused, since emptying the mirror takes a project down on purpose.
	if len(paths) == 0 {
		fmt.Println("The next publish would push no files.")
		return
	}

	// One file reads "1 file", any other count "N files".
	noun := "files"
	if len(paths) == 1 {
		noun = "file"
	}

	fmt.Printf("The next publish would push %d %s:\n", len(paths), noun)

	// Indented under the heading, as check's listing and the allowed findings are.
	for _, p := range paths {
		fmt.Printf("  %s\n", p)
	}
}

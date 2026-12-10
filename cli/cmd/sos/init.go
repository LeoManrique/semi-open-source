package main

import (
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LeoManrique/semi-open-source/cli/internal/config"
	"github.com/LeoManrique/semi-open-source/cli/internal/github"
	"github.com/LeoManrique/semi-open-source/cli/internal/gitx"
	"github.com/LeoManrique/semi-open-source/cli/internal/prompt"
	"github.com/LeoManrique/semi-open-source/cli/internal/publish"
	"github.com/LeoManrique/semi-open-source/cli/internal/refuse"
)

func cmdInit(args []string) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)

	// Flag errors and help go to stderr, keeping stdout for results.
	flags.SetOutput(os.Stderr)

	mirror := flags.String("mirror", "", "the public mirror, as a name of your own, owner/name or a URL (asked for on a terminal)")

	name := flags.String("name", "", "project name, the public commit message (default: the mirror's name)")

	branch := flags.String("branch", "", "branch to publish (default: the checked-out branch, asked for when the private remote's default differs)")

	create := flags.Bool("create", false, "create the mirror on GitHub if it does not exist")

	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: sos init [--mirror <repo>] [--name <name>] [--branch <branch>] [--create]")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		return err
	}

	// Parse stops at the first non-flag word, so refuse it instead of ignoring it.
	if flags.NArg() > 0 {
		flags.Usage()
		return fmt.Errorf("init takes no arguments, got %q", flags.Arg(0))
	}

	// Open before any question, so nobody answers one in the wrong directory.
	repo, err := gitx.Open(".")

	if err != nil {
		return err
	}

	// Refuse a second init with a clear message, before anything is asked or written.
	if config.Exists(repo.Dir) {
		return fmt.Errorf("%s/%s already exists: this repository is already initialized",
			config.Dir, config.File)
	}

	mirrorURL, given, err := chooseMirror(repo, *mirror, *create)

	if err != nil {
		return err
	}

	cfg := config.Config{
		Mirror: mirrorURL,
		Name:   chooseName(*name, given),
	}

	cfg.Branch, err = chooseBranch(repo, *branch)

	if err != nil {
		return err
	}

	// The index holds what is tracked, staged files included, so the seed never offers an untracked file.
	paths, err := repo.ListIndex()

	if err != nil {
		return err
	}

	if err = config.Scaffold(repo.Dir, cfg, seedInclude(paths)); err != nil {
		return err
	}

	fmt.Printf("Initialized sos in %s/\n", config.Dir)
	fmt.Printf("  mirror: %s\n", cfg.Mirror)
	fmt.Printf("  name:   %s\n", cfg.Name)
	fmt.Printf("  branch: %s\n", cfg.Branch)
	fmt.Printf("\nReview %s, then commit %s/: nothing publishes until you do.\n",
		config.IncludePath, config.Dir)
	return nil
}

// nameFromMirror takes the project name from the mirror as it was given: its
// last path element without ".git". you/project,
// https://host/you/project.git and git@host:you/project.git all give
// "project".
func nameFromMirror(mirror string) string {
	// Drop a trailing / so project.git/ still gives project.
	mirror = strings.TrimSuffix(mirror, "/")

	// The name follows the last / or :, so https:// and git@host: URLs both work.
	i := strings.LastIndexAny(mirror, "/:")

	// With no / or :, i is -1 and this keeps the whole string.
	last := mirror[i+1:]

	// Drop the .git that clone URLs usually end in.
	return strings.TrimSuffix(last, ".git")
}

// seedInclude returns the include's commented-out lines, one per top-level
// entry of paths, the index's paths: a directory with a trailing /, sorted,
// and .sos/ left out. An entry whose name holds a line break is left out too,
// and stderr names it.
func seedInclude(paths []string) []string {
	var entries []string

	for _, p := range paths {
		// The part before the first / is the top-level entry, and a / after it makes that a directory.
		name, _, isDir := strings.Cut(p, "/")

		// Nothing under .sos/ is ever published, so it is never offered.
		if name == config.Dir {
			continue
		}

		// A trailing / is how the include says directory.
		if isDir {
			name += "/"
		}

		entries = append(entries, name)
	}

	// Many paths share a directory, so sort, then drop the repeats.
	slices.Sort(entries)

	entries = slices.Compact(entries)

	var lines []string

	for _, entry := range entries {
		// A line break would end the commented-out line and leave the rest live, so the entry is left out, saying so.
		if strings.ContainsAny(entry, "\n\r") {
			fmt.Fprintf(os.Stderr, "%q is left out of %s, since its name holds a line break\n", entry, config.IncludePath)
			continue
		}

		// The leading / anchors the line, so it matches only the entry at the top.
		lines = append(lines, "# /"+escapeName(entry))
	}

	return lines
}

// patternChars escapes, each with a \, the characters a pattern reads as more
// than themselves.
var patternChars = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)

// escapeName returns entry as a pattern matching only itself: *, ?, [ and \
// escaped, and a trailing space or tab escaped too, since the matcher trims
// trailing blanks as .gitignore does.
func escapeName(entry string) string {
	escaped := patternChars.Replace(entry)

	// A \ before the last blank keeps it, and every blank before it, from being trimmed.
	if strings.HasSuffix(escaped, " ") || strings.HasSuffix(escaped, "\t") {
		return escaped[:len(escaped)-1] + `\` + escaped[len(escaped)-1:]
	}

	return escaped
}

// chooseName returns --name, or the name taken from mirror, the mirror as it
// was given.
func chooseName(given, mirror string) string {
	if given != "" {
		return given
	}

	// The mirror's name is public once the mirror exists, so the public commit message takes it unasked.
	return nameFromMirror(mirror)
}

// chooseBranch returns --branch, or the branch to publish found by comparing
// the checked-out branch with the private remote's default, asking when the
// two disagree. A remote that does not answer is an error naming the cause.
func chooseBranch(repo *gitx.Repo, given string) (string, error) {
	// --branch settles it without asking the remote anything.
	if given != "" {
		return given, nil
	}

	// A detached HEAD leaves current empty, and the remote's default can still stand in for it.
	current, headErr := repo.CurrentBranch()

	// Pick the remote as publish does, so init compares with the one publish checks.
	remote, configured, err := publish.PrivateRemote(repo, current)

	if err != nil {
		return "", err
	}

	// No remote to ask leaves no default.
	remoteDefault, found := "", false

	if configured {
		remoteDefault, found, err = repo.RemoteDefaultBranch(remote)

		if err != nil {
			return "", fmt.Errorf("reading the private remote %s: %w", remote, err)
		}
	}

	// With no remote, or an empty one, the checked-out branch is all there is to go on, and a detached HEAD has none.
	if !found && headErr != nil {
		return "", fmt.Errorf("%w: pass --branch to say which branch to publish", headErr)
	}

	if !found {
		return current, nil
	}

	// The two agree, so there is nothing to ask.
	if headErr == nil && current == remoteDefault {
		return current, nil
	}

	// A default is never taken without a terminal, so a script names the branch.
	if !prompt.Terminal() {
		return "", fmt.Errorf("HEAD is not on %s's default branch, %s: pass --branch to say which branch to publish", remote, remoteDefault)
	}

	return prompt.Ask(fmt.Sprintf("Branch to publish, %s's default", remote), remoteDefault)
}

// chooseMirror returns the mirror's URL to write, and the value it came from,
// --mirror's or the answer to the question, which the name is taken from. A
// mirror from the question that cannot be used is asked for again, and one
// from --mirror refuses.
func chooseMirror(repo *gitx.Repo, given string, create bool) (string, string, error) {
	// --mirror gets one try, since a script has nobody to give another.
	if given != "" {
		mirrorURL, err := useMirror(given, create)
		return mirrorURL, given, err
	}

	// With no terminal to ask on, the flag is the only way to give a mirror.
	if !prompt.Terminal() {
		return "", "", errors.New("--mirror is required when stdin is not a terminal")
	}

	// Suggest the mirror most people create: their own, named after this repository's directory.
	suggestion := filepath.Base(repo.Dir)

	// Enter gives the bare name, which means a repository of your own, so that is the one to view.
	suggested, err := withLogin(suggestion)

	if err != nil {
		return "", "", err
	}

	info, found, err := github.View(suggested)

	if err != nil {
		return "", "", fmt.Errorf("checking the suggested mirror %s: %w", suggested, err)
	}

	// A folder named after the private repository suggests it, so a private suggestion is dropped and Enter alone can never pick it.
	if found && info.IsPrivate {
		suggestion = ""
	}

	for {
		answer, err := prompt.Ask("Public mirror name on GitHub", suggestion)

		// End of input stops init, since asking again would read nothing again.
		if err != nil {
			return "", "", err
		}

		mirrorURL, err := useMirror(answer, create)

		if err == nil {
			return mirrorURL, answer, nil
		}

		// Another mirror cannot fix a missing gh, nor a stdin with no more answers, so stop instead of asking again.
		if errors.Is(err, github.ErrNotInstalled) || errors.Is(err, prompt.ErrNoAnswer) {
			return "", "", err
		}

		// Say why this one cannot be used, then ask again.
		fmt.Fprintf(os.Stderr, "sos: %v\n", err)
	}
}

// useMirror checks value, a name, an owner/name or a URL, with gh, creates
// the repository when it is missing and that is allowed, and returns the URL
// to write.
func useMirror(value string, create bool) (string, error) {
	// A bare name is a repository of your own, as gh repo create reads it, so every message after this names its owner too.
	value, err := withLogin(value)

	if err != nil {
		return "", err
	}

	info, found, err := github.View(value)

	if err != nil {
		return "", err
	}

	if !found {
		info, err = createMirror(value, create)
		if err != nil {
			return "", err
		}
	}

	// A private mirror could be the private repository under another name, so it cannot be used, however it was given.
	err = publish.RequirePublic(info, value)

	if err != nil {
		return "", err
	}

	// The first publish squashes whatever the mirror holds, so say so before it is lost.
	if !info.IsEmpty {
		fmt.Fprintf(os.Stderr, "%s already holds commits, and the first publish squashes them all into one\n", value)
	}

	// A URL is written as given, so init never swaps the address you chose.
	if !isOwnerName(value) {
		return value, nil
	}

	return urlFor(info)
}

// createMirror creates the missing repository value names, after --create or
// a yes, and returns it as gh reports it once it exists.
func createMirror(value string, create bool) (*github.Repo, error) {
	name, ok := githubName(value)

	// gh repo create only makes repositories on github.com.
	if !ok {
		return nil, refuse.New(fmt.Sprintf("the mirror %s does not exist, and sos can only create one on github.com", value))
	}

	asked := false

	// A terminal can still give the yes --create did not.
	if !create && prompt.Terminal() {
		asked = true
		yes, err := prompt.Confirm(fmt.Sprintf("Create %s on GitHub?", name))
		if err != nil {
			return nil, err
		}
		create = yes
	}

	// No yes means no mirror, so refuse, naming --create to whoever was not asked.
	if !create && asked {
		return nil, refuse.New(fmt.Sprintf("the mirror %s was not created", name))
	}
	if !create && !asked {
		return nil, refuse.New(fmt.Sprintf("the mirror %s does not exist on GitHub", name), "pass --create to create it")
	}

	if err := github.Create(name); err != nil {
		return nil, err
	}

	// Read it back, since the URL init writes is the one gh reports.
	info, found, err := github.View(name)

	if err != nil {
		return nil, err
	}

	// A repository gh just created and cannot find is nothing to write, so stop.
	if !found {
		return nil, fmt.Errorf("gh created %s, but gh repo view cannot find it", name)
	}

	return info, nil
}

// urlFor picks the URL to write for info under gh's git_protocol, as gh repo
// clone does: the SSH URL for ssh, the https one otherwise.
func urlFor(info *github.Repo) (string, error) {
	protocol, err := github.Protocol()

	if err != nil {
		return "", err
	}

	if protocol != "ssh" {
		return info.URL, nil
	}

	// View only checks the id and the https URL, so an empty SSH URL must never be written.
	if info.SSHURL == "" {
		return "", fmt.Errorf("gh gave no SSH URL for %s", info.URL)
	}

	return info.SSHURL, nil
}

// withLogin returns value with your GitHub login as its owner when it is a
// bare name, such as project, and value as it is when it is an owner/name or
// a URL.
func withLogin(value string) (string, error) {
	// An owner/name holds a /, and a URL a / or a :, so a value with neither is a bare name.
	if strings.ContainsAny(value, "/:") {
		return value, nil
	}

	login, err := github.Login()

	if err != nil {
		return "", fmt.Errorf("reading your GitHub login: %w", err)
	}

	return login + "/" + value, nil
}

// isOwnerName reports whether s is an owner/name, the form gh takes for a
// repository on github.com, rather than a URL or a path.
func isOwnerName(s string) bool {
	owner, name, ok := strings.Cut(s, "/")

	// A URL or an scp-style address holds a :, and a path starts with / or has more than one.
	return ok && owner != "" && name != "" && !strings.Contains(s, ":") && !strings.Contains(name, "/")
}

// githubName returns the owner/name value stands for on github.com: value
// itself when it is one, or the path of a github.com URL, such as
// https://github.com/you/project.git, ssh://git@github.com/you/project.git or
// git@github.com:you/project.git. ok is false for any other host.
func githubName(value string) (string, bool) {
	if isOwnerName(value) {
		return value, true
	}

	var host, repoPath string

	u, err := url.Parse(value)

	// url.Parse refuses an scp-style address, whose first segment holds a :, so those reach the else.
	if err == nil && u.Scheme != "" {
		host = u.Hostname()
		repoPath = u.Path
	} else {
		userHost, rest, ok := strings.Cut(value, ":")
		if !ok {
			return "", false
		}

		host = userHost
		// The host follows the user's @, when there is one.
		if _, afterAt, found := strings.CutLast(userHost, "@"); found {
			host = afterAt
		}

		repoPath = rest
	}

	// Host names ignore case, so GitHub.com is github.com too.
	if !strings.EqualFold(host, "github.com") {
		return "", false
	}

	name := strings.TrimSuffix(strings.Trim(repoPath, "/"), ".git")

	// Only one owner and one name make a repository gh can create.
	return name, isOwnerName(name)
}

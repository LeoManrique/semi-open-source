package harness

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/LeoManrique/semi-open-source/e2e/internal/ghstate"
	"github.com/stretchr/testify/require"
)

// GitHub is a test's fake GitHub, the state the fake gh answers from. Every
// repository the test makes shares it, so a mirror registered from one is the
// same mirror sos sees from another.
type GitHub struct {
	t    *testing.T
	path string // the state file
}

// Visibility is a repository's visibility on GitHub.
type Visibility int

const (
	Public Visibility = iota
	Private
)

// gitHubs holds each running test's GitHub, so NewRepo can reuse it.
var (
	gitHubsMu sync.Mutex
	gitHubs   = map[*testing.T]*GitHub{}
)

// gitHubFor returns the test's GitHub, creating it on first use.
func gitHubFor(t *testing.T) *GitHub {
	t.Helper()

	gitHubsMu.Lock()
	defer gitHubsMu.Unlock()

	if gh, ok := gitHubs[t]; ok {
		return gh
	}

	// The state file sits inside the directory go test -artifacts keeps, like the repositories.
	file, err := os.CreateTemp(t.ArtifactDir(), "github-*.json")
	require.NoError(t, err)
	require.NoError(t, file.Close())

	gh := &GitHub{t: t, path: file.Name()}

	// A user logged in on https, gh's own default protocol.
	err = (&ghstate.State{Login: "leo", Protocol: "https"}).Save(gh.path)
	require.NoError(t, err)

	gitHubs[t] = gh

	// Forget it once the test ends, so the map never outlives its test.
	t.Cleanup(func() {
		gitHubsMu.Lock()
		delete(gitHubs, t)
		gitHubsMu.Unlock()
	})

	return gh
}

// Add registers a repository that exists on GitHub as name, backed by bare.
func (g *GitHub) Add(name string, bare *Bare, visibility Visibility) {
	g.t.Helper()
	g.add(name, bare.Dir, visibility == Private, true)
}

// AddMissing registers a repository that does not exist yet, and returns the
// bare repository that gh repo create makes for it. Until then its directory
// is missing too.
func (g *GitHub) AddMissing(name string) *Bare {
	g.t.Helper()

	bare := &Bare{t: g.t, Dir: newBareDir(g.t)}
	g.add(name, bare.Dir, false, false)

	return bare
}

// add appends one repository to the state.
func (g *GitHub) add(name, dir string, private, exists bool) {
	g.t.Helper()

	g.update(func(s *ghstate.State) {
		s.Repos = append(s.Repos, ghstate.Repo{
			Name: name,
			Dir:  dir,
			// Distinct per repository, which is all sos compares ids for.
			ID:        fmt.Sprintf("R_fake%d", len(s.Repos)+1),
			IsPrivate: private,
			Exists:    exists,
		})
	})

	// Log it, so a failing test shows what GitHub held.
	g.t.Logf("on GitHub: %s at %s (exists %t, private %t)", name, dir, exists, private)
}

// SetLogin changes who gh says is logged in.
func (g *GitHub) SetLogin(login string) {
	g.t.Helper()
	g.update(func(s *ghstate.State) { s.Login = login })
}

// SetProtocol changes gh's git_protocol, https or ssh.
func (g *GitHub) SetProtocol(protocol string) {
	g.t.Helper()
	g.update(func(s *ghstate.State) { s.Protocol = protocol })
}

// Calls returns every gh call sos made so far, in order, each without the
// leading gh.
func (g *GitHub) Calls() [][]string {
	g.t.Helper()

	s, err := ghstate.Load(g.path)
	require.NoError(g.t, err)

	return s.Calls
}

// update loads the state, lets change edit it, and saves it.
func (g *GitHub) update(change func(*ghstate.State)) {
	g.t.Helper()

	s, err := ghstate.Load(g.path)
	require.NoError(g.t, err)

	change(s)

	require.NoError(g.t, s.Save(g.path))
}

// env is what every sos run gets: the fake gh first on PATH, so the real one is
// never reached, and the state it answers from.
func (g *GitHub) env() []string {
	return []string{
		"PATH=" + fakeGHDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		ghstate.Env + "=" + g.path,
	}
}

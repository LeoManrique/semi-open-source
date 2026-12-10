# sos — Roadmap

### v0.1 — one snapshot commit, published end to end
- [x] 01 Toolchain and skeleton
- [x] 02 gitx I: running git
- [x] 03 gitx II: reading objects
- [x] 04 gitx III: writing objects and remotes
- [x] 05 Harness I: throwaway repos
- [x] 06 Harness II: running sos
- [x] 07 Matcher I: `sos match`, literal names
- [x] 08 Matcher II: globs, classes, `**`
- [x] 09 Matcher III: anchoring, directories, negation, `.sos`, `-v`
- [x] 10 `sos init` I: scaffold and name
- [x] 11 `sos init` II: branch, second init, reading config
- [x] 12 The snapshot: the mirror fixture, the filtered tip tree
- [x] 13 Publishing the tip
- [x] 14 Republishing replaces the commit
- [x] 15 The mirror is never a remote
- [x] 16 The private remote
- [x] 17 Secret gate
- [x] 18 Content gates and `sos check`
- [x] 19 `sos diff`
- [x] 20 Release and install

### v0.2 — a simpler workflow
- [x] 21 The GitHub CLI and its fake
- [x] 22 `sos init` I: questions and the mirror
- [x] 23 `sos init` II: the name and the branch
- [x] 24 `sos init` III: the seeded include
- [x] 25 `sos ls`
- [x] 26 `sos check` goes online
- [x] 27 Secret allows by file and rule
- [x] 28 Publish pushes the private branch
- [x] 29 Hand test on syncden-src
- [x] 30 Folded into 36
- [x] 31 The mirror must be public
- [x] 32 `sos ls` before the commit
- [x] 33 Folded into 36
- [x] 34 Uncommitted `.sos/` refuses
- [x] 35 `sos ls` only lists
- [ ] 36 Release v0.2.0

### v0.3 — real history
- [ ] Per-commit replay from the last snapshot
- [ ] Mapping cache in `.git/sos/`
- [ ] Mirror verification with divergence reporting
- [ ] `sos repair`

### v0.4 — squash and status
- [ ] `sos squash`
- [ ] `sos status`

### v0.5 — adoption
- [ ] `sos adopt`

### Later
- [ ] Uniform committer identity (`[committer]` in the config)
- [ ] Warnings: commit-message lint, published content referencing excluded paths, `sos check --strict`
- [ ] Warn when a `!` line in `.sos/include` is overridden by a later line that includes the same paths
- [ ] Identity-aware mirror comparison
- [ ] Refuse a public mirror that is the private remote, by GitHub id
- [ ] Skip a publish when the published files are unchanged
- [ ] Restore full test coverage: refusal edge cases, unit tests
- [ ] Tests for `install.sh`: its checksum refusal and its `sosx` branch
- [ ] Release tags pushed by sos, and multiple branches
- [ ] Retroactive redaction of published history
- [ ] `--with-history`: publish a newly included path's full private history
- [ ] Author-identity privacy mapping
- [ ] Custom secret-scan rules
- [ ] Contribution backflow: public PR to private patch across the redaction boundary

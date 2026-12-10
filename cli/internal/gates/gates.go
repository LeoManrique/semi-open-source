// Package gates inspects the public commit before it is pushed, and refuses
// what must not be published.
package gates

import "fmt"

// Finding is one thing in the public commit that must not be published.
type Finding struct {
	Where       string // a published path, or the project name
	Line        int    // 1-based; 0 when the finding is not about one line
	Detail      string
	Fingerprint string // the .sos/secret-allow entry, <path>:<rule-id>, that lets it through; "" when nothing can
}

// location renders where the finding is, as "where:line", or as where alone
// when the finding is not about one line.
func (f Finding) location() string {
	// Line 0 means the finding is about a whole file, so leave the line out.
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.Where, f.Line)
	}
	return f.Where
}

// String renders a finding for a refusal, as "where:line: detail", followed,
// when an entry can let it through, by how to review it and the entry.
func (f Finding) String() string {
	// No fingerprint means nothing can let the finding through, so print none.
	if f.Fingerprint == "" {
		return f.location() + ": " + f.Detail
	}

	// The hint is added here, not in Detail, so a finding already let through never shows it.
	return fmt.Sprintf("%s: %s; remove it, or once reviewed commit its entry to .sos/secret-allow [%s]", f.location(), f.Detail, f.Fingerprint)
}

// Allowed renders a finding an entry let through, as "where:line: detail
// [entry]", with no hint, since it was already reviewed.
func (f Finding) Allowed() string {
	return fmt.Sprintf("%s: %s [%s]", f.location(), f.Detail, f.Fingerprint)
}

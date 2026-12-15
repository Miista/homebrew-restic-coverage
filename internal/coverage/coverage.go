// Package coverage is the audit core: everything data-like on disk must be
// included by restic, excluded by restic (an exclude rule matched it while
// walking the sources), matched by a profile exclude, or matched by a
// documented ignore pattern. What remains is new, undecided data.
package coverage

import (
	"strings"

	"restic-coverage/internal/match"
)

// Report is the outcome of one audit.
type Report struct {
	Violations []string // undecided paths (sorted, as ondisk was sorted)
	Checked    int      // data-like files considered
	Skipped    int      // unreadable entries the scan could not look into
}

// OK reports whether everything on disk is accounted for.
func (r Report) OK() bool { return len(r.Violations) == 0 }

// Audit diffs the on-disk data files against the included set, then drops
// what restic itself reported as excluded (a path, or anything below an
// excluded directory), then filters the remainder through the
// accounted-for patterns (profile excludes + ignore file).
func Audit(included, excluded, ondisk, patterns []string) Report {
	inc := make(map[string]struct{}, len(included))
	for _, p := range included {
		inc[p] = struct{}{}
	}
	rep := Report{Checked: len(ondisk)}
	for _, f := range ondisk {
		if _, ok := inc[f]; ok {
			continue
		}
		if underAny(f, excluded) {
			continue
		}
		if match.Any(f, patterns) {
			continue
		}
		rep.Violations = append(rep.Violations, f)
	}
	return rep
}

// underAny reports whether path is one of dirs or lies below one of them.
// "Below" means a whole path component: /a/sub covers /a/sub/x, not /a/subway.
func underAny(path string, dirs []string) bool {
	for _, d := range dirs {
		if path == d || strings.HasPrefix(path, d+"/") {
			return true
		}
	}
	return false
}

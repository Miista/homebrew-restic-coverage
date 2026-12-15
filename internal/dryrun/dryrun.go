// Package dryrun extracts the source of truth for the audit from restic
// itself: the exact backup command resticprofile would run, the files that
// command would include, and the exclude patterns it carries. Nothing here
// reimplements restic's glob logic — we only parse restic's own answers.
package dryrun

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"restic-coverage/internal/run"
)

var (
	cmdRe      = regexp.MustCompile(`dry-run: (.*restic backup .*)$`)
	includedRe = regexp.MustCompile(`^(?:new|changed|modified|unchanged) +(.*?)(?:, saved in .*)?$`)
	// restic prints "excluded PATH" for every path inside a backup source that
	// an exclude rule matched, whatever the mechanism (--exclude,
	// --exclude-file, --iexclude, --exclude-if-present, ...). Paths outside
	// every source are never walked, so they never appear here: "excluded"
	// always means a deliberate rule, never "not covered".
	excludedRe = regexp.MustCompile(`^excluded +(.*)$`)
)

// Command asks resticprofile for the exact restic backup command of the
// given profile. Hooks (run-before etc.) are displayed but not executed.
func Command(r run.Runner, profile string) (string, error) {
	out, _ := r.Shell(fmt.Sprintf("resticprofile --dry-run --no-ansi -n %q backup 2>&1", profile))
	for _, line := range strings.Split(out, "\n") {
		if m := cmdRe.FindStringSubmatch(line); m != nil {
			return m[1], nil
		}
	}
	return "", fmt.Errorf("could not derive the restic backup command for profile %q (%s):\n%s",
		profile, r.Where(), strings.TrimSpace(out))
}

// Excludes returns the --exclude patterns of a backup command line, with
// shell quoting stripped.
func Excludes(cmdline string) []string {
	var pats []string
	for _, tok := range strings.Fields(cmdline) {
		if v, ok := strings.CutPrefix(tok, "--exclude="); ok {
			pats = append(pats, strings.Trim(v, `"'`))
		}
	}
	return pats
}

// Sources returns the positional (non-flag) arguments of a backup command
// line — the backup sources.
func Sources(cmdline string) []string {
	fields := strings.Fields(cmdline)
	var srcs []string
	for i, tok := range fields {
		if i < 2 { // "restic backup" (possibly with a leading path)
			continue
		}
		if strings.HasPrefix(tok, "-") {
			continue
		}
		srcs = append(srcs, strings.Trim(tok, `"'`))
	}
	return srcs
}

// HostRoot derives the host-side root of the audited tree from the backup
// sources: the shortest .../docker prefix among them. Returns "" when no
// source matches, in which case the caller must be told explicitly.
func HostRoot(cmdline string) string {
	re := regexp.MustCompile(`^(/home/[^/]+/docker)/`)
	for _, s := range Sources(cmdline) {
		if m := re.FindStringSubmatch(s); m != nil {
			return m[1]
		}
	}
	return ""
}

// Walk is restic's own answer for every path it visited in the backup
// sources: what it would back up, and what an exclude rule kept out.
type Walk struct {
	Included []string // would be backed up
	Excluded []string // matched an exclude rule; a directory covers everything below it
}

// WalkSources runs the backup command with --dry-run -vv and returns every
// path restic would include and every path it excluded, normalized: the
// scanRoot prefix (the in-container mount of the audited tree) is rewritten
// to hostRoot, and directory entries lose their trailing slash. Both lists
// are sorted and de-duplicated. An empty include list is an error (restic
// failed or the profile backs up nothing).
func WalkSources(r run.Runner, cmdline, scanRoot, hostRoot string) (Walk, error) {
	out, _ := r.Shell(cmdline + " --dry-run --verbose=2 2>/dev/null")
	inc, exc := map[string]struct{}{}, map[string]struct{}{}
	norm := func(p string) string {
		p = strings.TrimSuffix(p, "/")
		if scanRoot != "" && scanRoot != hostRoot {
			if rest, ok := strings.CutPrefix(p, scanRoot); ok {
				p = hostRoot + rest
			}
		}
		return p
	}
	for _, line := range strings.Split(out, "\n") {
		if m := includedRe.FindStringSubmatch(line); m != nil {
			inc[norm(m[1])] = struct{}{}
		} else if m := excludedRe.FindStringSubmatch(line); m != nil {
			exc[norm(m[1])] = struct{}{}
		}
	}
	if len(inc) == 0 {
		return Walk{}, fmt.Errorf("restic dry-run produced no file list (%s)", r.Where())
	}
	return Walk{Included: sorted(inc), Excluded: sorted(exc)}, nil
}

// Included is WalkSources without the excluded paths.
func Included(r run.Runner, cmdline, scanRoot, hostRoot string) ([]string, error) {
	w, err := WalkSources(r, cmdline, scanRoot, hostRoot)
	if err != nil {
		return nil, err
	}
	return w.Included, nil
}

func sorted(set map[string]struct{}) []string {
	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

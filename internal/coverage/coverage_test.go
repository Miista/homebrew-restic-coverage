package coverage

import (
	"reflect"
	"testing"
)

func TestAudit(t *testing.T) {
	included := []string{
		"/d/pi/linkding/data/db.sqlite3",
		"/d/pi/pihole/data/toml/pihole.toml",
	}
	ondisk := []string{
		"/d/pi/linkding/data/db.sqlite3",     // backed up
		"/d/pi/pihole/data/toml/pihole.toml", // backed up
		"/d/pi/pihole/data/gravity.db",       // ignore pattern
		"/d/pi/homeassistant/data/tts/x.mp3", // profile exclude
		"/d/pi/newservice/data/state.db",     // VIOLATION
		"/d/pi/other/data/thing.log",         // profile exclude *.log
	}
	patterns := []string{
		"homeassistant/data/tts", // profile exclude style (relative)
		"*.log",                  // profile exclude style (glob)
		"*/pi/pihole/data/*",     // ignore file style (anchored glob)
	}
	rep := Audit(included, nil, ondisk, patterns)
	if rep.Checked != len(ondisk) {
		t.Errorf("Checked = %d, want %d", rep.Checked, len(ondisk))
	}
	want := []string{"/d/pi/newservice/data/state.db"}
	if !reflect.DeepEqual(rep.Violations, want) {
		t.Errorf("Violations = %v, want %v", rep.Violations, want)
	}
	if rep.OK() {
		t.Error("OK must be false with violations")
	}
}

func TestAuditClean(t *testing.T) {
	rep := Audit([]string{"/a"}, nil, []string{"/a"}, nil)
	if !rep.OK() || rep.Violations != nil {
		t.Errorf("clean audit: %+v", rep)
	}
}

func TestAuditIgnoreOverlapsSource(t *testing.T) {
	// an ignore pattern covering a parent of a backed-up path must not hide
	// the backed-up file (it is included) but must absorb its siblings
	included := []string{"/d/pihole/data/toml/pihole.toml"}
	ondisk := []string{
		"/d/pihole/data/toml/pihole.toml",
		"/d/pihole/data/gravity.db",
	}
	rep := Audit(included, nil, ondisk, []string{"*/pihole/data/*"})
	if !rep.OK() {
		t.Errorf("Violations = %v, want none", rep.Violations)
	}
}

// restic's own "excluded" report accounts for a file (exact path) and for
// everything below an excluded directory, by whole path component only.
// Everything else stays a violation.
func TestAuditResticExcluded(t *testing.T) {
	excluded := []string{
		"/d/svc/data/live.db", // an --exclude-file entry, say
		"/d/svc/cache",        // an excluded directory
	}
	for _, tc := range []struct {
		file      string
		violation bool
	}{
		{"/d/svc/data/live.db", false},     // excluded exactly
		{"/d/svc/cache/a.bin", false},      // below an excluded dir
		{"/d/svc/cache/deep/b.bin", false}, // deeper below it
		{"/d/svc/cachex/c.bin", true},      // shares the name prefix only
		{"/d/svc/data/live.db-wal", true},  // a sibling of an excluded file is not excluded
		{"/d/svc/data", true},              // the parent of an excluded file is not excluded
		{"/d/other/state.db", true},        // restic never mentioned it
	} {
		rep := Audit(nil, excluded, []string{tc.file}, nil)
		if got := !rep.OK(); got != tc.violation {
			t.Errorf("%s: violation=%v, want %v", tc.file, got, tc.violation)
		}
	}
}

// An empty excluded list changes nothing (the pre-existing behaviour).
func TestAuditNoExcludedIsUnchanged(t *testing.T) {
	ondisk := []string{"/d/a", "/d/b"}
	rep := Audit([]string{"/d/a"}, nil, ondisk, nil)
	if want := []string{"/d/b"}; !reflect.DeepEqual(rep.Violations, want) {
		t.Errorf("Violations = %v, want %v", rep.Violations, want)
	}
}

package report

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Golden files pin every byte each report writes, so a refactor cannot change output
// without a failing test.
func TestGoldenReports(t *testing.T) {
	oldLocal := time.Local
	time.Local = time.FixedZone("EST", -5*60*60)
	defer func() { time.Local = oldLocal }()

	now := time.Date(2026, time.December, 9, 7, 0, 0, 0, time.Local)
	w, a := fixtureAt(now)
	for name, report := range allReports() {
		t.Run(name, func(t *testing.T) {
			got := captureAt(t, now, func(r *Renderer) {
				report(r, Build(w, a, r.Formatter))
			})
			path := filepath.Join("testdata", "golden", name+".txt")
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s output does not match %s\n--- got ---\n%s\n--- want ---\n%s", name, path, got, want)
			}
		})
	}
}

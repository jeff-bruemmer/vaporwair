package terminal

import (
	"os"
	"path/filepath"
	"testing"
)

// Cron runs with stdin on /dev/null, where nobody can answer a prompt.
func TestIsRejectsWhatIsNotATerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	file, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pipe, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	defer w.Close()

	for name, f := range map[string]*os.File{"/dev/null": null, "a file": file, "a pipe": pipe} {
		if Is(f) {
			t.Errorf("%s reads as a terminal", name)
		}
	}
}

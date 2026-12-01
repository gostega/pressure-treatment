package score

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gostega/pressure-treatment/target"
)

func TestRunCommand(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "s.sh")
	os.WriteFile(script, []byte("#!/bin/sh\necho '{\"adopter\": {\"passed\": true, \"anything\": [1]}, \"world\": null}'\n"), 0o755)
	tg := target.Target{Dir: dir, Scorer: []string{"sh", "{target}/s.sh", "{checkout}"}}
	s, err := Run(dir, tg, "/c", "/b", "/r", "/w", "/repo")
	if err != nil {
		t.Fatal(err)
	}
	if string(s.World) != "null" || len(s.Adopter) == 0 {
		t.Errorf("scores = %s / %s", s.Adopter, s.World)
	}
	if _, err := os.Stat(filepath.Join(dir, "score.json")); err != nil {
		t.Error("score.json not written")
	}

	os.WriteFile(script, []byte("#!/bin/sh\necho '{\"adopter\": {\"ratio\": 2}}'\n"), 0o755)
	if _, err := Run(dir, tg, "/c", "/b", "/r", "/w", "/repo"); err == nil {
		t.Error("score without passed accepted")
	}
	if _, err := Run(dir, target.Target{}, "", "", "", "", ""); !errors.Is(err, ErrNoScorer) {
		t.Errorf("no scorer: %v", err)
	}
}

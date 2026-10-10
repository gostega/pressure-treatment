package persona

import (
	"path/filepath"
	"testing"
)

func TestLoadAll(t *testing.T) {
	files, _ := filepath.Glob("../personas/*.yaml")
	if len(files) == 0 {
		t.Fatal("no personas")
	}
	for _, f := range files {
		p, err := Load(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if p.ActionBudget < 20 {
			t.Errorf("%s: action budget %d is not a budget", f, p.ActionBudget)
		}
	}
}

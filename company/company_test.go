package company

import (
	"path/filepath"
	"testing"
)

func TestLoadAll(t *testing.T) {
	files, _ := filepath.Glob("../companies/*/company.yaml")
	if len(files) == 0 {
		t.Fatal("no companies")
	}
	for _, f := range files {
		if _, err := Load(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

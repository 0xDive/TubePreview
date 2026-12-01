package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The import graph is an executable ownership boundary, not a diagram that can drift.
func TestInternalDependencies(t *testing.T) {
	const prefix = "github.com/0xDive/TubePreview/internal/"
	allowed := map[string][]string{
		"domain":       {},
		"youtube":      {"domain"},
		"images":       {"domain"},
		"store":        {"domain"},
		"scan":         {"domain", "youtube", "images", "store"},
		"httpapi":      {"domain", "youtube", "scan", "store"},
		"architecture": {},
	}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		dir := filepath.Base(filepath.Dir(path))
		deps, ok := allowed[dir]
		if !ok {
			t.Errorf("%s: module has no declared ownership boundary", path)
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			name, err := strconv.Unquote(i.Path.Value)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			dep := strings.TrimPrefix(name, prefix)
			ok := false
			for _, d := range deps {
				if dep == d {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("%s: %s may not depend on %s", path, dir, dep)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

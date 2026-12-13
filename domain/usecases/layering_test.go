package usecases

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// outerLayers are the packages the domain must never import (the dependency rule of Clean Architecture).
var outerLayers = []string{
	"github.com/kosatnkn/catalyst/v3/infra",
	"github.com/kosatnkn/catalyst/v3/persistence",
	"github.com/kosatnkn/catalyst/v3/presentation",
}

// TestDomainDoesNotImportOuterLayers parses every non-test Go file under `domain/` and fails
// if one of them imports infra, persistence or presentation. The domain must only depend on
// its own `boundary` interfaces, with the outer layers passing their implementations in.
func TestDomainDoesNotImportOuterLayers(t *testing.T) {
	// tests run in the package dir, so the domain root is one level up
	root := ".."
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			for _, outer := range outerLayers {
				if p == outer || strings.HasPrefix(p, outer+"/") {
					t.Errorf("%s imports %s, the domain must not depend on an outer layer", path, p)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
}

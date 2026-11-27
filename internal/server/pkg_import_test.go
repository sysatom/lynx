package server_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPkgMustNotImportInternal(t *testing.T) {
	root := filepath.Join("..", "..", "pkg")
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			require.NotContainsf(t, path, "/internal/", "%s imports %s", path, imp.Path.Value)
			require.Falsef(t, strings.HasPrefix(path, "github.com/sysatom/lynx/internal/"), "%s", path)
		}
		return nil
	})
	require.NoError(t, err)
}

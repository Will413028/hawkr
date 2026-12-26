package arch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type listedPackage struct {
	ImportPath   string
	Export       string
	Imports      []string
	TestImports  []string
	XTestImports []string
	Dir          string
	GoFiles      []string
}

func decodeList(root string, cmd *exec.Cmd) ([]listedPackage, error) {
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list 失敗：%w\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	var pkgs []listedPackage
	for {
		var p listedPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, p)
	}
}

func LoadModuleRoots(ctx context.Context, root string, modules []string, integration bool) (map[string]*types.Package, error) {
	paths := map[string]string{}
	for _, m := range modules {
		paths[m] = modulesPath + m
	}
	return loadPackages(ctx, root, paths, integration)
}

func loadPackages(ctx context.Context, root string, paths map[string]string, integration bool) (map[string]*types.Package, error) {
	tags := ""
	if integration {
		tags = integrationTag
	}
	args := []string{"list", "-tags", tags, "-export", "-deps", "-json=ImportPath,Export"}
	args = append(args, slices.Sorted(maps.Values(paths))...)
	listed, err := decodeList(root, exec.CommandContext(ctx, "go", args...))
	if err != nil {
		return nil, err
	}
	imp := listedImporter(token.NewFileSet(), listed)
	out := map[string]*types.Package{}
	for name, path := range paths {
		pkg, err := imp.Import(path)
		if err != nil {
			return nil, err
		}
		out[name] = pkg
	}
	return out, nil
}

func listedImporter(fset *token.FileSet, listed []listedPackage) types.Importer {
	exports := map[string]string{}
	for _, p := range listed {
		exports[p.ImportPath] = p.Export
	}
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if exports[path] == "" {
			return nil, fmt.Errorf("沒有 %s 的 export 資料", path)
		}
		return os.Open(exports[path])
	})
}

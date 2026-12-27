package httpapi

import (
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	modmoderation "github.com/Will413028/hawkr/backend/internal/modules/moderation"
	modsocial "github.com/Will413028/hawkr/backend/internal/modules/social"
)

var (
	protoPackage = regexp.MustCompile(`(?m)^package\s+([\w.]+)\s*;`)
	protoService = regexp.MustCompile(`(?m)^service\s+(\w+)\s*\{`)
)

func contractServices(t *testing.T) []string {
	t.Helper()
	var out []string
	root := filepath.Join("..", "..", "..", "api")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".proto") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		pkg := protoPackage.FindSubmatch(src)
		if pkg == nil {
			t.Fatalf("%s 沒有 package", path)
		}
		for _, m := range protoService.FindAllSubmatch(src, -1) {
			out = append(out, string(pkg[1])+"."+string(m[1]))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func TestEveryServiceInTheContractIsMounted(t *testing.T) {
	var mounted []string
	services, err := connectServices(Deps{Moderation: &modmoderation.Module{}, Social: &modsocial.Module{}, ClosingOrders: struct{ httpseller.ClosingOrders }{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range services {
		mounted = append(mounted, strings.Trim(s.path, "/"))
	}
	slices.Sort(mounted)
	want := contractServices(t)
	if !slices.Equal(mounted, want) {
		t.Fatalf("單體掛的 service = %v，api/ 宣告的 = %v", mounted, want)
	}
}

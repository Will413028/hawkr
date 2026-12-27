package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSuspensionEntriesAreOnlyCalledByModeration(t *testing.T) {
	root := moduleRoot(t)
	scanned, allowed := 0, 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			res, err := CheckRestrictedCalls(filepath.ToSlash(rel), src, SuspensionEntries)
			if err != nil {
				return err
			}
			scanned++
			allowed += res.Allowed
			for _, v := range res.Violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 || allowed < 3 {
		t.Fatalf("只掃到 %d 個檔、在允許的目錄看到 %d 處：檢查範圍不對", scanned, allowed)
	}
}

func TestCheckRestrictedCallsFlagsEveryCallerOutsideTheAllowedDirs(t *testing.T) {
	const call = "package x\n\nfunc f() { _ = m.identity.SuspendAccount(ctx, 1) }\n"
	const unsuspend = "package x\n\nfunc f() { _, _, _ = id.UnsuspendAccount(ctx, 1, \"r\") }\n"
	const value = "package x\n\nfunc f() { g := id.SuspendAccount; _ = g }\n"
	const clean = "package x\n\nfunc f() { _ = m.Suspend(ctx, 1); _ = AuthoritySuspendAccount; _ = pb.SuspendAccountRequest{} }\n"
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"其他模組呼叫 SuspendAccount", "internal/modules/seller/internal/case/case.go", call, 1},
		{"其他模組呼叫 UnsuspendAccount", "internal/modules/buyer/buyer.go", unsuspend, 1},
		{"legacy 直接呼叫", "internal/legacy/accountservice/server.go", call, 1},
		{"httpapi 取方法值", "internal/httpapi/identity/admin.go", value, 1},
		{"cmd 直接呼叫", "cmd/hawkr/main.go", call, 1},
		{"composition root 直接呼叫", "internal/app/identity.go", call, 1},
		{"名稱相近的識別字不算", "internal/modules/seller/seller.go", clean, 0},
		{"moderation 可以呼叫", "internal/modules/moderation/internal/handle/handle.go", call, 0},
		{"identity 自己的實作可以", "internal/modules/identity/internal/account/account.go", call, 0},
		{"目錄名只是前綴相同的不算", "internal/modules/moderationx/x.go", call, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := CheckRestrictedCalls(c.file, []byte(c.src), SuspensionEntries)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Violations) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(res.Violations), c.want, res.Violations)
			}
			if c.want == 0 && c.name != "名稱相近的識別字不算" && res.Allowed != 1 {
				t.Fatalf("允許的目錄裡看到 %d 處，預期 1", res.Allowed)
			}
		})
	}
}

func TestSuspensionEntriesAllowListIsExact(t *testing.T) {
	got := strings.Join(SuspensionEntries.AllowedDirs, ",")
	if got != "internal/modules/moderation,internal/modules/identity" {
		t.Fatalf("允許呼叫停權入口的目錄 = %s", got)
	}
}

func TestLLMClientCallsOnlyInPlatformLLM(t *testing.T) {
	root := moduleRoot(t)
	scanned := 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.Contains(path, "/testdata/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			res, err := CheckRestrictedPackageCalls(filepath.ToSlash(rel), src, LLMClientCalls)
			if err != nil {
				return err
			}
			scanned++
			for _, v := range res.Violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestCheckRestrictedPackageCallsResolvesTheImport(t *testing.T) {
	const imp = "import \"google.golang.org/genai\"\n"
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"呼叫 NewClient", "internal/modules/assistant/x.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 1},
		{"測試檔也算", "internal/modules/assistant/x_test.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 1},
		{"函式值", "internal/httpapi/x.go", "package x\n" + imp + "var f = genai.NewClient\n", 1},
		{"別名", "cmd/hawkr/main.go", "package x\nimport g \"google.golang.org/genai\"\nfunc f() { _, _ = g.NewClient(ctx, nil) }\n", 1},
		{"dot import", "cmd/hawkr/main.go", "package x\nimport . \"google.golang.org/genai\"\nfunc f() { _, _ = NewClient(ctx, nil) }\n", 1},
		{"只用型別", "internal/modules/assistant/x.go", "package x\n" + imp + "var c *genai.Content\nvar p = genai.NewContentFromText(\"a\", genai.RoleUser)\n", 0},
		{"其他套件的 NewClient", "internal/modules/assistant/x.go", "package x\nimport \"example.com/other\"\nfunc f() { _ = other.NewClient() }\n", 0},
		{"沒 import 的同名變數", "internal/modules/assistant/x.go", "package x\nfunc f() { genai := t; _ = genai.NewClient }\n", 0},
		{"platform/llm 可以", "internal/platform/llm/llm.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 0},
		{"目錄名只是前綴相同的不算", "internal/platform/llmx/x.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := CheckRestrictedPackageCalls(c.file, []byte(c.src), LLMClientCalls)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Violations) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(res.Violations), c.want, res.Violations)
			}
		})
	}
}

func TestBuyerRestrictionEntriesAreOnlyCalledByModeration(t *testing.T) {
	root := moduleRoot(t)
	scanned := 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			res, err := CheckRestrictedCalls(filepath.ToSlash(rel), src, BuyerRestrictionEntries)
			if err != nil {
				return err
			}
			scanned++
			for _, v := range res.Violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestBuyerRestrictionEntriesFlagOtherCallers(t *testing.T) {
	const restrict = "package x\n\nfunc f() { _, _, _ = m.buyers.RestrictBuyer(ctx, in) }\n"
	const lift = "package x\n\nfunc f() { g := buyers.LiftRestriction; _ = g }\n"
	for _, c := range []struct {
		file, src string
		want      int
	}{
		{"internal/httpapi/buyer/admin.go", restrict, 1},
		{"internal/modules/seller/seller.go", lift, 1},
		{"internal/modules/moderationx/x.go", restrict, 1},
		{"internal/modules/moderation/internal/handle/handle.go", restrict, 0},
		{"internal/modules/buyer/buyer.go", lift, 0},
	} {
		res, err := CheckRestrictedCalls(c.file, []byte(c.src), BuyerRestrictionEntries)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Violations) != c.want {
			t.Errorf("%s：違規 %d 處，預期 %d：%v", c.file, len(res.Violations), c.want, res.Violations)
		}
	}
}

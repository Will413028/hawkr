package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchFourModulesApperrCallsCarryNoSentenceLiterals(t *testing.T) {
	root := moduleRoot(t)
	for _, m := range []string{"coupon", "crm", "im", "review"} {
		t.Run(m, func(t *testing.T) {
			var files []string
			err := filepath.WalkDir(filepath.Join(root, "internal", "modules", m), func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
					files = append(files, path)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			apperrCalls := 0
			for _, path := range files {
				src, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if generatedFile(src) {
					continue
				}
				apperrCalls += strings.Count(string(src), "apperr.")
				got, err := CheckApperrLiterals(path, src)
				if err != nil {
					t.Fatal(err)
				}
				for _, v := range got {
					t.Error(v)
				}
			}
			if apperrCalls < 3 {
				t.Fatalf("%s 只掃到 %d 處 apperr：檢查範圍不對", m, apperrCalls)
			}
		})
	}
}

func TestSocialApperrCallsCarryNoSentenceLiterals(t *testing.T) {
	root := moduleRoot(t)
	var files []string
	err := filepath.WalkDir(filepath.Join(root, "internal", "modules", "social"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join(root, "internal", "app", "social.go"))
	apperrCalls, scanned := 0, 0
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if generatedFile(src) {
			continue
		}
		scanned++
		apperrCalls += strings.Count(string(src), "apperr.")
		got, err := CheckApperrLiterals(path, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range got {
			t.Error(v)
		}
	}
	if scanned < 20 || apperrCalls < 30 {
		t.Fatalf("只掃到 %d 個檔、%d 處 apperr：檢查範圍不對", scanned, apperrCalls)
	}
}

func TestModerationApperrCallsCarryNoSentenceLiterals(t *testing.T) {
	root := moduleRoot(t)
	var files []string
	err := filepath.WalkDir(filepath.Join(root, "internal", "modules", "moderation"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	apperrCalls, scanned := 0, 0
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if generatedFile(src) {
			continue
		}
		scanned++
		apperrCalls += strings.Count(string(src), "apperr.")
		got, err := CheckApperrLiterals(path, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range got {
			t.Error(v)
		}
	}
	if scanned < 6 || apperrCalls < 20 {
		t.Fatalf("只掃到 %d 個檔、%d 處 apperr：檢查範圍不對", scanned, apperrCalls)
	}
}

func TestCheckApperrLiteralsFlagsSentencesOnly(t *testing.T) {
	const src = `package x

func f(ctx context.Context, err error) error {
	_ = apperr.InvalidInputOn([]string{"ProductID"}, "%s", text.X(loc))
	_ = apperr.NotFound("%s", text.Y(loc))
	_ = apperr.WithCause(apperr.Unavailable("暫時無法確認商品"), err)
	_ = apperr.PermissionDenied("需要" + "登入")
	_ = apperr.InvalidInput(fmt.Sprintf("bad %d", 1))
	_ = other.Thing("字串")
	_ = apperr.FailedPrecondition("the post has a pending review").WithReason(apperr.ReasonX)
	_ = apperr.FailedPrecondition("沒有原因的句子").WithCause(err)
	_ = model.WithReason(apperr.FailedPrecondition("the tag limit is reached"), model.ReasonTagLimit)
	_ = apperr.InvalidInputOn([]string{apperr.IndexedField("Names", 1)}, "%s", text.Z(loc))
	_ = apperr.VersionConflict("the row was modified since it was read")
	return nil
}
`
	got, err := CheckApperrLiterals("x.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("要抓到 5 處（Unavailable 的句子、兩段相加各一、Sprintf 的格式字串、沒帶 WithReason 的 FailedPrecondition），實際 %d：%v", len(got), got)
	}
	for _, v := range got {
		if strings.Contains(v, "pending review") || strings.Contains(v, "was modified") || strings.Contains(v, "tag limit") || strings.Contains(v, "Names") || strings.Contains(v, "other") || strings.Contains(v, `"%s"`) || strings.Contains(v, "ProductID") {
			t.Errorf("不該被抓：%s", v)
		}
	}
}

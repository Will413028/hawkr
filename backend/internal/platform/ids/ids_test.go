package ids_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	low  = "0192a000-0000-7000-8000-000000000001"
	high = "0192a000-0000-7000-8000-000000000002"
)

func sku(s string) ids.SkuID { return ids.From[ids.SkuID](uuid.MustParse(s)) }

func TestTextForms(t *testing.T) {
	id := sku(low)
	for name, got := range map[string]string{
		"String": id.String(),
		"%s":     fmt.Sprintf("%s", id), //nolint:staticcheck // the %s verb is the behaviour under test
		"%v":     fmt.Sprintf("%v", id),
		"Sprint": fmt.Sprint(&id),
	} {
		if got != low {
			t.Errorf("%s = %q，預期 %q", name, got, low)
		}
	}
	if got, want := fmt.Sprintf("%x %q", id, id), fmt.Sprintf("%x %q", id.UUID(), id.UUID()); got != want {
		t.Errorf("%%x %%q = %s，uuid.UUID 是 %s", got, want)
	}
	if got := fmt.Sprint((*ids.SkuID)(nil)); got != "<nil>" {
		t.Errorf("nil 指標 = %q", got)
	}
}

func TestJSONMatchesUUID(t *testing.T) {
	type typed struct {
		A ids.SkuID            `json:"a"`
		B *ids.SkuID           `json:"b"`
		C ids.SkuID            `json:"c,omitzero"`
		D ids.SkuID            `json:"d,omitempty"`
		E map[ids.SkuID]string `json:"e"`
		F []ids.SkuID          `json:"f"`
	}
	type plain struct {
		A uuid.UUID            `json:"a"`
		B *uuid.UUID           `json:"b"`
		C uuid.UUID            `json:"c,omitzero"`
		D uuid.UUID            `json:"d,omitempty"`
		E map[uuid.UUID]string `json:"e"`
		F []uuid.UUID          `json:"f"`
	}
	u := uuid.MustParse(low)
	id := sku(low)
	for _, c := range []struct {
		typed typed
		plain plain
	}{
		{},
		{typed{A: id, B: &id, C: id, D: id, E: map[ids.SkuID]string{id: "x"}, F: []ids.SkuID{id}}, plain{A: u, B: &u, C: u, D: u, E: map[uuid.UUID]string{u: "x"}, F: []uuid.UUID{u}}},
	} {
		got, err := json.Marshal(c.typed)
		if err != nil {
			t.Fatal(err)
		}
		want, err := json.Marshal(c.plain)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("JSON = %s，uuid.UUID 是 %s", got, want)
		}
		var back typed
		if err := json.Unmarshal(got, &back); err != nil {
			t.Fatal(err)
		}
		if back.A != c.typed.A {
			t.Errorf("讀回 %s，預期 %s", back.A, c.typed.A)
		}
	}
}

func TestSlogWritesTheText(t *testing.T) {
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "id", sku(low))
	if !strings.Contains(buf.String(), `"id":"`+low+`"`) {
		t.Errorf("log = %s", buf.String())
	}
}

func TestParseAndGenerate(t *testing.T) {
	id, err := ids.Parse[ids.SkuID](low)
	if err != nil || id != sku(low) {
		t.Fatalf("Parse = %s, %v", id, err)
	}
	if _, err := ids.Parse[ids.SkuID]("nope"); err == nil {
		t.Fatal("不是 UUID 的字串要回錯誤")
	}
	if got := ids.New[ids.SkuID](func() uuid.UUID { return uuid.MustParse(high) }); got != sku(high) {
		t.Fatalf("New = %s", got)
	}
}

func TestConversionsKeepNil(t *testing.T) {
	if ids.FromPtr[ids.SkuID](nil) != nil || ids.FromSlice[ids.SkuID](nil) != nil || ids.UUIDs[ids.SkuID](nil) != nil {
		t.Fatal("nil 要維持 nil")
	}
	u := uuid.MustParse(low)
	if got := ids.FromPtr[ids.SkuID](&u); got == nil || *got != sku(low) {
		t.Fatalf("FromPtr = %v", got)
	}
	in := []uuid.UUID{uuid.MustParse(high), u}
	typed := ids.FromSlice[ids.SkuID](in)
	if !slices.Equal(ids.UUIDs(typed), in) {
		t.Fatalf("往返 = %v", ids.UUIDs(typed))
	}
	if got := ids.FromSlice[ids.SkuID]([]uuid.UUID{}); got == nil || len(got) != 0 {
		t.Fatalf("空切片 = %#v", got)
	}
}

func TestCompareAndZero(t *testing.T) {
	list := []ids.SkuID{sku(high), sku(low)}
	slices.SortFunc(list, ids.SkuID.Compare)
	if list[0] != sku(low) {
		t.Fatalf("排序 = %v", list)
	}
	var zero ids.SkuID
	if !zero.IsZero() || sku(low).IsZero() || zero.UUID() != uuid.Nil() {
		t.Fatal("零值判斷錯誤")
	}
}

func TestPgxValues(t *testing.T) {
	v, err := sku(low).UUIDValue()
	if err != nil || !v.Valid || uuid.UUID(v.Bytes) != uuid.MustParse(low) {
		t.Fatalf("UUIDValue = %v, %v", v, err)
	}
	var id ids.SkuID
	if err := id.ScanUUID(v); err != nil || id != sku(low) {
		t.Fatalf("ScanUUID = %s, %v", id, err)
	}
	if err := id.ScanUUID(pgtype.UUID{}); err == nil {
		t.Fatal("NULL 掃進非指標要回錯誤")
	}
}

func TestMixingEntitiesDoesNotCompile(t *testing.T) {
	const header = "package main\n\nimport (\n\t\"uuid\"\n\n\t\"github.com/Will413028/hawkr/backend/internal/platform/ids\"\n)\n\nfunc takes(ids.SkuID) {}\n\nfunc main() {\n\tvar u uuid.UUID\n\tvar p ids.ProductID\n\ts := ids.From[ids.SkuID](u)\n\t_, _ = p, s\n"
	for name, c := range map[string]struct {
		body string
		want string
	}{
		"正確用法":     {"takes(s)", ""},
		"傳別的實體":    {"takes(p)", "cannot use p"},
		"型別互轉":     {"takes(ids.SkuID(p))", "cannot convert p"},
		"直接傳 uuid": {"takes(u)", "cannot use u"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, err := os.MkdirTemp(".", "compile-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			file := filepath.Join(dir, "main.go")
			if err := os.WriteFile(file, []byte(header+"\t"+c.body+"\n}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.CommandContext(t.Context(), "go", "vet", file).CombinedOutput()
			if c.want == "" {
				if err != nil {
					t.Fatalf("要能編譯：%s", out)
				}
				return
			}
			if err == nil || !strings.Contains(string(out), c.want) {
				t.Fatalf("要編譯失敗並提到 %q：%s", c.want, out)
			}
		})
	}
}

package amego

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

const officialAppKey = "sHeq7t8G1wiQvhAuIM27"

func TestSignatureOfficialGoldenFixtures(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		data string
		unix int64
		want string
	}{
		{"ban_query 陣列", `[{"ban":"45444444"}]`, 1787577174, "418571bfda957d168bffeb2a728f591a"},
		{"barcode 含加號", `{"barCode":"/TRM+O+P"}`, 1787577174, "5a928f1c56c093d3bf1a19544baeb6e5"},
		{"invoice_query 物件", `{"OrderId":"A20200817105934","BuyerIdentifier":"45444444"}`, 1628136135, "e69e42249735e2e07d76a952c33ccea4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := signature(tc.data, tc.unix, officialAppKey); got != tc.want {
				t.Fatalf("signature = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSignatureIsLowercaseHex(t *testing.T) {
	t.Parallel()
	got := signature(`{"a":"B"}`, 1, officialAppKey)
	if got != strings.ToLower(got) {
		t.Fatalf("signature 必須是小寫 hex，得到 %q", got)
	}
	if len(got) != 32 {
		t.Fatalf("signature 必須 32 碼，得到 %d", len(got))
	}
}

func TestEncodeOnceMatchesOfficialGoldenPayload(t *testing.T) {
	t.Parallel()
	payload := struct {
		OrderID         string `json:"OrderId"`
		BuyerIdentifier string `json:"BuyerIdentifier"`
	}{OrderID: "A20200817105934", BuyerIdentifier: "45444444"}
	got, err := encodeOnce(payload)
	if err != nil {
		t.Fatalf("encodeOnce: %v", err)
	}
	const want = `{"OrderId":"A20200817105934","BuyerIdentifier":"45444444"}`
	if got != want {
		t.Fatalf("encodeOnce = %q, want %q", got, want)
	}
	if s := signature(got, 1628136135, officialAppKey); s != "e69e42249735e2e07d76a952c33ccea4" {
		t.Fatalf("golden sign 對不上: %q", s)
	}
}

func TestEncodeOnceNoTrailingNewline(t *testing.T) {
	t.Parallel()
	got, err := encodeOnce(map[string]string{"a": "b"})
	if err != nil {
		t.Fatalf("encodeOnce: %v", err)
	}
	if strings.HasSuffix(got, "\n") {
		t.Fatalf("encodeOnce 不得留下尾端換行: %q", got)
	}
}

func TestEncodeOnceDiffersFromStdMarshalOnHTMLChars(t *testing.T) {
	t.Parallel()
	payload := map[string]string{"OrderId": "A&B<C>D"}
	once, err := encodeOnce(payload)
	if err != nil {
		t.Fatalf("encodeOnce: %v", err)
	}
	twice, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if once == string(twice) {
		t.Fatal("encodeOnce 與 json.Marshal 在含 & < > 的 payload 上必須不同，" +
			"否則『序列化一次』的變異測試沒有鑑別力")
	}
	if signature(once, 1, officialAppKey) == signature(string(twice), 1, officialAppKey) {
		t.Fatal("兩種序列化的 sign 必須不同")
	}
}

func TestBuildFormStandardSingleEncoding(t *testing.T) {
	t.Parallel()
	data := `{"barCode":"/TRM+O+P"}`
	form := buildForm("12345678", data, 1787577174, "deadbeef")
	encoded := form.Encode()
	if !strings.Contains(encoded, "%2B") {
		t.Fatalf("form 編碼必須把 + 編成 %%2B: %s", encoded)
	}
	parsed, err := url.ParseQuery(encoded)
	if err != nil {
		t.Fatalf("ParseQuery: %v", err)
	}
	if parsed.Get("data") != data {
		t.Fatalf("解碼後的 data = %q, want %q", parsed.Get("data"), data)
	}
	if parsed.Get("time") != "1787577174" {
		t.Fatalf("time = %q", parsed.Get("time"))
	}
	if parsed.Get("invoice") != "12345678" {
		t.Fatalf("invoice = %q", parsed.Get("invoice"))
	}
}

func TestMaskSignKeepsEightChars(t *testing.T) {
	t.Parallel()
	full := "418571bfda957d168bffeb2a728f591a"
	if got := maskSign(full); got != "418571bf" {
		t.Fatalf("maskSign = %q, want 418571bf", got)
	}
	if got := maskSign("abc"); got != "abc" {
		t.Fatalf("短字串應原樣回傳, 得到 %q", got)
	}
}

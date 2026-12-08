package usecase

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestLooksLikePDF(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		want        bool
	}{
		{"content-type 正確", "application/pdf", "anything", true},
		{"magic bytes 正確（content-type 缺）", "", "%PDF-1.7\n...", true},
		{"magic bytes 正確（content-type 錯）", "text/html", "%PDF-1.4", true},
		{"過期回中文純文字 → 必須擋下", "text/plain; charset=utf-8", "檔案已過期，請重新查詢", false},
		{"HTML 錯誤頁 → 必須擋下", "text/html", "<html><body>error</body></html>", false},
		{"空 body → 必須擋下", "", "", false},
		{"%PDF- 在中間不算", "text/html", "error %PDF- error", false},
	}
	for _, c := range cases {
		if got := looksLikePDF(c.contentType, []byte(c.body)); got != c.want {
			t.Errorf("%s: looksLikePDF(%q, %q)=%v want %v", c.name, c.contentType, c.body, got, c.want)
		}
	}
}

func TestDownloadStyleFor(t *testing.T) {
	cases := []struct {
		name  string
		taxID string
		want  int
	}{
		{"十個 0（B2C 無統編佔位）→ 0", "0000000000", 0},
		{"空字串 → 0", "", 0},
		{"有真統編 → 1", "12345678", 1},
	}
	for _, c := range cases {
		got := downloadStyleFor(domain.Document{RecipientTaxID: c.taxID})
		if got != c.want {
			t.Errorf("%s: downloadStyleFor(%q)=%d want %d", c.name, c.taxID, got, c.want)
		}
	}
}

func TestIsNotDownloadable(t *testing.T) {
	if !isNotDownloadable(&amego.APIError{Code: "53", Msg: "該發票類型不可下載"}) {
		t.Error("code 53 應判為不可下載")
	}
	if !isNotDownloadable(&amego.APIError{Code: "53", Msg: "載具發票中獎前無法下載"}) {
		t.Error("code 53 的另一個語意也應判為不可下載（不可只靠 msg 分支）")
	}
	if isNotDownloadable(&amego.APIError{Code: "10", Msg: "系統維護中"}) {
		t.Error("code 10 是暫時性故障，應該重試而不是停止")
	}
	if isNotDownloadable(errors.New("connection reset")) {
		t.Error("非 APIError 應該重試")
	}
}

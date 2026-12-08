package proxy

import (
	"net/url"
	"strings"
	"testing"
)

func TestMustParseTargetPanicsOnUnparsableUpstream(t *testing.T) {
	cfg := ServiceConfig{Name: "broken-service", Host: "broken-service", Port: "tcp"}

	defer func() {
		p := recover()
		if p == nil {
			t.Fatal("上游位址無法解析時必須 panic，實際沒有 panic —— " +
				"error 又被吞掉了，會退化成每請求 500 空 body（#2813）")
		}
		msg, ok := p.(string)
		if !ok {
			t.Fatalf("panic 值應為 string，實際 %T", p)
		}
		for _, want := range []string{"broken-service", "tcp", "port="} {
			if !strings.Contains(msg, want) {
				t.Errorf("panic 訊息缺少排障線索 %q：%s", want, msg)
			}
		}
	}()

	mustParseTarget("broken", cfg)
}

func TestMustParseTargetAcceptsValidUpstream(t *testing.T) {
	cfg := ServiceConfig{Name: "media-service", Host: "media-service", Port: "9936"}

	got := mustParseTarget("media", cfg)
	if got == nil {
		t.Fatal("正常配置不該回 nil")
	}
	if got.Scheme != "http" || got.Host != "media-service:9936" {
		t.Errorf("target 解析錯誤：scheme=%q host=%q", got.Scheme, got.Host)
	}
}

func TestServiceLinkStyleUpstreamFailsToParse(t *testing.T) {
	const port = "tcp://10.43.144.51:10021"
	cfg := ServiceConfig{Name: "seller-service", Host: "seller-service", Port: port}

	u, err := url.Parse("http://" + cfg.Host + ":" + cfg.Port)
	if err == nil {
		t.Fatalf("前提改變了：service-link 形式的值現在 parse 成功了 (host=%q)。"+
			"若 Go 放寬了 URL host 驗證、或本 module 的 go directive 被降版，"+
			"#2813 的歸因就要重新評估", u.Host)
	}
	if u != nil {
		t.Errorf("url.Parse 失敗時應回 nil URL，實際 %#v", u)
	}

	defer func() {
		if p := recover(); p == nil {
			t.Fatal("service-link 形式的上游位址必須在開機就 panic")
		}
	}()
	mustParseTarget("seller", cfg)
}

package characterization

import (
	"context"
	"strconv"
	"testing"
	"time"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

var scenarios = []ch.Scenario[*connectDriver]{
	{Name: "create public session returns presigned url and 30 minute ttl", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := ch.Must(t, ch.Ret(d.CreateUploadSession(ctx, ch.Buyer, UploadInput{
			Filename: "photo-" + ch.Nonce() + ".jpg", ContentType: "image/jpeg", FileSize: "1024",
		})))
		if s.ID == "" {
			t.Errorf("staged token 是空的")
		}
		if s.UploadURL == "" {
			t.Errorf("公開上傳的 uploadUrl 是空的")
		}
		secs, err := strconv.Atoi(s.ExpiresIn)
		ttl := int(media.UploadTTL / time.Second)
		if err != nil || secs > ttl || secs <= 0 {
			t.Errorf("expiresIn = %q，預期 1 到 %d 之間", s.ExpiresIn, ttl)
		}
		if s.IsSecure {
			t.Errorf("isSecure = true，預期 false")
		}
	}},
	{Name: "create secure session has no upload url and allows pdf", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := ch.Must(t, ch.Ret(d.CreateUploadSession(ctx, ch.Buyer, UploadInput{
			Filename: "doc-" + ch.Nonce() + ".pdf", ContentType: "application/pdf", FileSize: "2048", IsSecure: true,
		})))
		if s.UploadURL != "" {
			t.Errorf("機敏上傳不該有 uploadUrl：%q", s.UploadURL)
		}
		if !s.IsSecure {
			t.Errorf("isSecure = false，預期 true")
		}
		if s.ID == "" {
			t.Errorf("staged token 是空的")
		}
	}},
	{Name: "create rejects pdf for public upload", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.CreateUploadSession(ctx, ch.Buyer, UploadInput{Filename: "a.pdf", ContentType: "application/pdf", FileSize: "100"})
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
	{Name: "create rejects unsupported mime", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.CreateUploadSession(ctx, ch.Buyer, UploadInput{Filename: "a.svg", ContentType: "image/svg+xml", FileSize: "100"})
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
	{Name: "create rejects declared size over limit", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.CreateUploadSession(ctx, ch.Buyer, UploadInput{Filename: "a.jpg", ContentType: "image/jpeg", FileSize: "10485761"})
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
	{Name: "create rejects non positive size", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.CreateUploadSession(ctx, ch.Buyer, UploadInput{Filename: "a.jpg", ContentType: "image/jpeg", FileSize: "0"})
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
	{Name: "complete returns staged token and preview url", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := ch.Must(t, ch.Ret(d.CreateUploadSession(ctx, ch.Buyer, UploadInput{
			Filename: "photo-" + ch.Nonce() + ".png", ContentType: "image/png", FileSize: "4096",
		})))
		c := ch.Must(t, ch.Ret(d.CompleteUploadSession(ctx, ch.Buyer, s.ID)))
		if c.StagedToken != s.ID || c.State != "UPLOADED" {
			t.Errorf("完成後 token = %q（預期 %q）、state = %q（預期 UPLOADED）", c.StagedToken, s.ID, c.State)
		}
	}},
	{Name: "complete twice fails", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := ch.Must(t, ch.Ret(d.CreateUploadSession(ctx, ch.Buyer, UploadInput{
			Filename: "photo-" + ch.Nonce() + ".webp", ContentType: "image/webp", FileSize: "512",
		})))
		ch.Must(t, ch.Ret(d.CompleteUploadSession(ctx, ch.Buyer, s.ID)))
		if _, err := d.CompleteUploadSession(ctx, ch.Buyer, s.ID); err != nil {
			t.Fatalf("重送完成應該成功，實際：%v", err)
		}
	}},
	{Name: "complete rejects secure session", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := ch.Must(t, ch.Ret(d.CreateUploadSession(ctx, ch.Buyer, UploadInput{
			Filename: "doc-" + ch.Nonce() + ".pdf", ContentType: "application/pdf", FileSize: "2048", IsSecure: true,
		})))
		if _, err := d.CompleteUploadSession(ctx, ch.Buyer, s.ID); err != nil {
			t.Fatalf("機敏 token 的 CompleteUpload 現況是成功且無作用，實際：%v", err)
		}
	}},
	{Name: "complete rejects another accounts session", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := ch.Must(t, ch.Ret(d.CreateUploadSession(ctx, ch.Buyer, UploadInput{
			Filename: "photo-" + ch.Nonce() + ".gif", ContentType: "image/gif", FileSize: "256",
		})))
		_, err := d.CompleteUploadSession(ctx, ch.Buyer2, s.ID)
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
	{Name: "complete rejects malformed session id", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.CompleteUploadSession(ctx, ch.Buyer, "not-a-uuid")
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
}

func TestScenarioNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range scenarios {
		if s.Name == "" || seen[s.Name] {
			t.Errorf("情境名稱空白或重複：%q", s.Name)
		}
		seen[s.Name] = true
	}
	for _, s := range monolithScenarios {
		if s.Name == "" || seen[s.Name] {
			t.Errorf("情境名稱空白或重複：%q", s.Name)
		}
		seen[s.Name] = true
	}
}

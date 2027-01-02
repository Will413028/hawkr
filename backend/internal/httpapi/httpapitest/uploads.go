//go:build integration

package httpapitest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/rand/v2"
	"sync"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Upload struct {
	Token     string
	AssetID   ids.AssetID
	ObjectKey string
}

type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

type uploadKey struct {
	name string
	by   media.Uploader
}

type Uploads struct {
	db    *db.DB
	media *media.Module
	mu    sync.Mutex
	done  map[uploadKey]Upload
}

func NewUploads(d *db.DB, m *media.Module) *Uploads {
	return &Uploads{db: d, media: m, done: map[uploadKey]Upload{}}
}

func PNG(t TB, seed string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	random := rand.NewChaCha8(sha256.Sum256([]byte(seed)))
	for y := 0; y < 64; y += 8 {
		for x := 0; x < 64; x += 8 {
			var rgb [3]byte
			if _, err := random.Read(rgb[:]); err != nil {
				t.Fatalf("%v", err)
			}
			draw.Draw(img, image.Rect(x, y, x+8, y+8), image.NewUniform(color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}), image.Point{}, draw.Src)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatalf("%v", err)
	}
	return b.Bytes()
}

func (u *Uploads) Public(t TB, by media.Uploader, name string) Upload {
	t.Helper()
	return u.stage(t, by, name, func(ctx context.Context) (string, error) {
		r, err := u.media.PutPublic(ctx, by, bytes.NewReader(PNG(t, fmt.Sprintf("%s/%s/%s", by.AccountID, by.AdminID, name))))
		return r.Token, err
	})
}

func (u *Uploads) Secure(t TB, by media.Uploader, name string, content []byte) Upload {
	t.Helper()
	return u.stage(t, by, name, func(ctx context.Context) (string, error) {
		r, err := u.media.PutSecure(ctx, by, bytes.NewReader(content), int64(len(content)))
		return r.Token, err
	})
}

func (u *Uploads) Expired(t TB, by media.Uploader, name string) Upload {
	t.Helper()
	staged := u.Secure(t, by, name, []byte("%PDF-1.4 expired"))
	tag, err := u.db.Pool().Exec(context.Background(), `UPDATE media.staged_uploads SET expires_at = '2000-01-01' WHERE COALESCE(asset_id, planned_asset_id) = $1`, staged.AssetID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("讓暫存上傳 %s 過期：%d 列, %v", name, tag.RowsAffected(), err)
	}
	return staged
}

func (u *Uploads) stage(t TB, by media.Uploader, name string, put func(context.Context) (string, error)) Upload {
	t.Helper()
	u.mu.Lock()
	defer u.mu.Unlock()
	key := uploadKey{name: name, by: by}
	if done, ok := u.done[key]; ok {
		return done
	}
	ctx := context.Background()
	var known []uuid.UUID
	if err := u.db.Pool().QueryRow(ctx, `SELECT coalesce(array_agg(id), '{}') FROM media.staged_uploads`).Scan(&known); err != nil {
		t.Fatalf("%v", err)
	}
	token, err := put(ctx)
	if err != nil {
		t.Fatalf("暫存上傳 %s：%v", name, err)
	}
	staged := Upload{Token: token}
	if err := u.db.Pool().QueryRow(ctx, `SELECT a.id, a.object_key FROM media.staged_uploads s
		JOIN media.assets a ON a.id = COALESCE(s.asset_id, s.planned_asset_id) WHERE s.id <> ALL($1)`, known).Scan(&staged.AssetID, &staged.ObjectKey); err != nil {
		t.Fatalf("讀取暫存上傳 %s 的資產：%v", name, err)
	}
	u.done[key] = staged
	return staged
}

func (u *Uploads) Staged(t TB, token string) ids.AssetID {
	t.Helper()
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, done := range u.done {
		if done.Token == token {
			return done.AssetID
		}
	}
	t.Fatalf("沒有暫存過這個權杖")
	return ids.AssetID{}
}

//go:build integration

package refusal_test

import (
	"context"
	"net/http"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

func (w *world) secureUpload(t *testing.T, a actor, size int64) (token, id string) {
	t.Helper()
	begun, err := w.stack.Media.BeginSecureUpload(context.Background(), media.Uploader{AccountID: a.account}, size)
	begun = must(t, begun, err)
	return begun.Token, w.text(t, "SELECT id::text FROM media.staged_uploads WHERE uploader_account_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1", a.account)
}

func (w *world) uploadsOf(a actor) func(*testing.T) string {
	return w.snapshot(
		from("media.staged_uploads WHERE uploader_account_id = $1", a.account),
		from("media.secure_chunks WHERE asset_id IN (SELECT planned_asset_id FROM media.staged_uploads WHERE uploader_account_id = $1)", a.account),
	)
}

const chunkBody = "%PDF-1.4 refusal"

func (w *world) putChunk(who actor, token, index string) (proto.Message, error) {
	return w.fileRequest(who, http.MethodPut, "/api/files/secure_uploads/"+token+"/chunks/"+index, chunkBody)
}

func previewCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	content := "機敏" + nonce()
	token := w.uploads.Secure(t, media.Uploader{AccountID: a.account}, "secure-"+nonce(), []byte("%PDF-1.4 "+content)).Token
	get := func(who actor, sent string) (proto.Message, error) {
		return w.fileRequest(who, http.MethodGet, "/api/files/secure_uploads/"+sent, "")
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return get(b, sent) },
		owner: func(t *testing.T) {
			_, err := get(a, token)
			ownerOK(t, err)
		},
		snapshot: w.uploadsOf(a),
		secrets:  []string{content},
	}
}

func chunkTokenCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	token, id := w.secureUpload(t, a, int64(len(chunkBody)))
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return w.putChunk(b, sent, "0") },
		owner: func(t *testing.T) {
			_, err := w.putChunk(a, token, "0")
			ownerOK(t, err)
		},
		snapshot: w.uploadsOf(a),
		secrets:  []string{id},
	}
}

func fileCases() map[string]caseSetup {
	return map[string]caseSetup{
		"GET /api/files/secure_uploads/{token} token":                previewCase,
		"PUT /api/files/secure_uploads/{token}/chunks/{index} token": chunkTokenCase,
	}
}

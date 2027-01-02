package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type countingGetStore struct {
	*storage.Fake
	gets int
}

func (c *countingGetStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	c.gets++
	return c.Fake.Get(ctx, key)
}

func TestChunkedReader_CloseAtASegmentBoundaryStopsLaterReads(t *testing.T) {
	st := &countingGetStore{Fake: storage.NewFake()}
	if err := st.Put(t.Context(), storage.PutInput{Key: "k1", Body: bytes.NewReader([]byte("x")), Size: 1, ContentType: "application/octet-stream"}); err != nil {
		t.Fatal(err)
	}
	r := &chunkedReader{ctx: t.Context(), store: st, asset: ids.New[ids.AssetID](uuid.New), keys: []string{"k0", "k1"}, next: 1}
	if err := r.Close(); err != nil {
		t.Fatalf("Close：%v", err)
	}
	if _, err := r.Read(make([]byte, 8)); !errors.Is(err, errClosed) {
		t.Fatalf("Close 之後 Read err = %v，預期 errClosed", err)
	}
	if st.gets != 0 {
		t.Fatalf("Close 之後開了 %d 個物件", st.gets)
	}
}

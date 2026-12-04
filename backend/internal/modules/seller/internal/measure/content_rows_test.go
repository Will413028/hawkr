package measure

import (
	"reflect"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
)

func TestInsertContentsParamsKeepsParallelArraysAligned(t *testing.T) {
	m := ids(1)[0]
	evidenceID := ids(6)[5]
	in := []model.TakedownContent{
		{ContentRef: model.ContentRef{Kind: model.ContentComment, ID: ids(4)[3]}},
		{ContentRef: model.ContentRef{Kind: model.ContentChatMessage, ID: ids(5)[4]}, EvidenceRef: &model.EvidenceSnapshotRef{OwnerKind: model.EvidenceOwnerIM, SnapshotID: evidenceID}},
		{ContentRef: model.ContentRef{Kind: model.ContentProduct, ID: ids(3)[2]}},
	}
	got := insertContentsParams(m, in)
	want := store.InsertMeasureContentsParams{
		MeasureID:           m,
		Kinds:               []string{"COMMENT", "CHAT_MESSAGE", "PRODUCT"},
		Ids:                 []uuid.UUID{in[0].ID, in[1].ID, in[2].ID},
		EvidenceOwnerKinds:  []string{"", "IM", ""},
		EvidenceSnapshotIds: []uuid.UUID{uuid.Nil(), evidenceID, uuid.Nil()},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

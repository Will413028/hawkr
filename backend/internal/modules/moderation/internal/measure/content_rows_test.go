package measure

import (
	"reflect"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func TestInsertContentsParamsKeepsParallelArraysAligned(t *testing.T) {
	m := ids(1)[0]
	evidenceID := ids(6)[5]
	in := []sanction.TakedownContent{
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Comment, ID: ids(4)[3]}},
		{ContentRef: contentkind.ContentRef{Kind: contentkind.ChatMessage, ID: ids(5)[4]}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerIM, SnapshotID: evidenceID}},
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: ids(3)[2]}},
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

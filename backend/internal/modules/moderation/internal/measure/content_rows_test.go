package measure

import (
	"reflect"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestInsertContentsParamsKeepsParallelArraysAligned(t *testing.T) {
	m := numberedIDs(1)[0]
	evidenceID := numberedIDs(6)[5]
	in := []sanction.TakedownContent{
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Comment, ID: numberedIDs(4)[3]}},
		{ContentRef: contentkind.ContentRef{Kind: contentkind.ChatMessage, ID: numberedIDs(5)[4]}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerIM, SnapshotID: evidenceID}},
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: numberedIDs(3)[2]}},
	}
	got := insertContentsParams(ids.From[ids.MeasureID](m), in)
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

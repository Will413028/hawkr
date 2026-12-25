package rows

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
)

type MessageRow struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	Seq            int64
	SenderKind     string
	MessageType    string
	Content        *string
	ImageAssetID   *uuid.UUID
	ImageObjectKey *string
	CreatedAt      time.Time
	ErasedAt       *time.Time
	Hidden         bool
	AuthorGone     bool
}

func Message(r MessageRow) model.Message {
	m := model.Message{
		ID: r.ID, ConversationID: r.ConversationID, Seq: r.Seq,
		SenderKind: model.PartyKind(r.SenderKind), Type: model.MessageType(r.MessageType),
		CreatedAt: r.CreatedAt, Hidden: r.Hidden, Erased: r.ErasedAt != nil || r.AuthorGone,
	}
	if m.Hidden || m.Erased {
		return m
	}
	m.Text = r.Content
	if r.ImageAssetID != nil && r.ImageObjectKey != nil {
		m.Image = &model.Image{AssetID: *r.ImageAssetID, ObjectKey: *r.ImageObjectKey}
	}
	return m
}

func Before(in []store.ListMessagesBeforeRow) []model.Message {
	out := make([]model.Message, len(in))
	for i, r := range in {
		out[i] = Message(MessageRow(r))
	}
	return out
}

func After(in []store.ListMessagesAfterRow) []model.Message {
	out := make([]model.Message, len(in))
	for i, r := range in {
		out[i] = Message(MessageRow(r))
	}
	return out
}

func PreviewOf(senderKind, messageType string, content *string, erased, hidden bool) model.Preview {
	p := model.Preview{Type: model.MessageType(messageType), SenderKind: model.PartyKind(senderKind), Hidden: hidden, Erased: erased}
	if hidden || p.Erased || content == nil || p.Type != model.TypeText {
		return p
	}
	text := truncate(*content, model.MaxPreviewRunes)
	p.Text = &text
	return p
}

func truncate(s string, n int) string {
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}

func Hide(r store.ImHide, created bool) model.Hide {
	h := model.Hide{ID: r.ID, MessageID: r.MessageID, Category: r.ReasonCategory, Text: r.ReasonText, AdminID: r.AdminID, HiddenAt: r.HiddenAt, RestoredAt: r.RestoredAt, Created: created}
	if r.SourceRef != nil {
		h.SourceRef = *r.SourceRef
	}
	return h
}

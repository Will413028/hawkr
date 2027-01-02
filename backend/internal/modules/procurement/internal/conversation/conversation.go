package conversation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	DefaultPageSize = 20

	MaxPageSize = 50

	MaxTitleRunes = 40
)

type Service struct {
	DB        *db.DB
	Now       func() time.Time
	Retention *retention.Service
}

type token struct {
	UpdatedAt int64                         `json:"u"`
	ID        ids.ProcurementConversationID `json:"i"`
}

func encodeToken(t time.Time, id ids.ProcurementConversationID) string {
	b, _ := json.Marshal(token{UpdatedAt: t.UnixMicro(), ID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeToken(raw string) (token, bool) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return token{}, false
	}
	var t token
	if err := json.Unmarshal(b, &t); err != nil || t.ID.IsZero() {
		return token{}, false
	}
	if t.UpdatedAt < minTokenMicro {
		return token{}, false
	}
	return t, true
}

var minTokenMicro = time.Date(-4712, 1, 2, 0, 0, 0, 0, time.UTC).UnixMicro()

func (s Service) List(ctx context.Context, buyerID ids.BuyerID, pageSize int32, pageToken string) (model.ConversationPage, error) {
	switch {
	case pageSize < 0:
		return model.ConversationPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page_size must not be negative").On("page_size")
	case pageSize == 0:
		pageSize = DefaultPageSize
	case pageSize > MaxPageSize:
		pageSize = MaxPageSize
	}
	q := store.New(s.DB.Conn(ctx))
	var rows []store.ProcurementConversation
	var err error
	if pageToken == "" {
		rows, err = q.ListConversations(ctx, store.ListConversationsParams{BuyerID: buyerID, PageSize: pageSize + 1})
	} else {
		t, ok := decodeToken(pageToken)
		if !ok {
			return model.ConversationPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page_token is not a valid page token").On("page_token")
		}
		rows, err = q.ListConversationsAfter(ctx, store.ListConversationsAfterParams{
			BuyerID: buyerID, AfterUpdatedAt: time.UnixMicro(t.UpdatedAt).UTC(), AfterID: t.ID.UUID(), PageSize: pageSize + 1,
		})
	}
	if err != nil {
		return model.ConversationPage{}, fmt.Errorf("conversation：列出對話：%w", err)
	}
	var out model.ConversationPage
	more := len(rows) > int(pageSize)
	if more {
		rows = rows[:pageSize]
	}
	for _, r := range rows {
		out.Conversations = append(out.Conversations, model.ConversationSummary{
			ID: r.ID, Title: r.Title, LastMessagePreview: r.LastMessagePreview, UpdateTime: r.UpdatedAt,
		})
	}
	if more {
		last := rows[len(rows)-1]
		out.NextPageToken = encodeToken(last.UpdatedAt, last.ID)
	}
	return out, nil
}

func ValidTitle(l uitext.Locale, raw string) (string, error) {
	t := trimtext.Trim(raw)
	if t == "" || utf8.RuneCountInString(t) > MaxTitleRunes || strings.IndexFunc(t, isLineBreakOrControl) >= 0 {
		return "", apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorTitleInvalid(l, proctext.ErrorTitleInvalidArgs{Max: MaxTitleRunes})).On("title")
	}
	return t, nil
}

func isLineBreakOrControl(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }

func (s Service) Rename(ctx context.Context, buyerID ids.BuyerID, id ids.ProcurementConversationID, title string) error {
	t, err := ValidTitle(uitext.LocaleFrom(ctx), title)
	if err != nil {
		return err
	}
	n, err := store.New(s.DB.Conn(ctx)).RenameConversation(ctx, store.RenameConversationParams{ID: id, BuyerID: buyerID, Title: t, Now: s.Now()})
	if err != nil {
		return fmt.Errorf("conversation：改名：%w", err)
	}
	if n == 0 {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorConversationNotFound(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func (s Service) Delete(ctx context.Context, buyerID ids.BuyerID, id ids.ProcurementConversationID) error {
	return s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		if err := q.LockBuyerSubmits(ctx, buyerID.UUID()); err != nil {
			return fmt.Errorf("conversation：鎖買家的送出：%w", err)
		}
		conv, err := q.GetConversationIncludingDeleted(ctx, store.GetConversationIncludingDeletedParams{ID: id, BuyerID: buyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorConversationNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("conversation：讀取對話：%w", err)
		}
		if conv.DeletedAt != nil {
			return nil
		}
		return s.Retention.PurgeConversation(ctx, conv, nil)
	})
}

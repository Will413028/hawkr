package blocks

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type BuyerAccounts interface {
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (uuid.UUID, error)
}

type StoreReader interface {
	Store(ctx context.Context, storeID uuid.UUID) (seller.Store, error)
}

type Identities struct {
	Buyers BuyerAccounts
	Stores StoreReader
}

func (i Identities) RejectSamePerson(ctx context.Context, buyerID ids.BuyerID, storeID uuid.UUID) error {
	store, err := i.Stores.Store(ctx, storeID)
	if err != nil {
		return err
	}
	owner, err := i.Buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return err
	}
	if owner == store.AccountID {
		return apperr.ForUser(apperr.KindInvalidInput, text.BlocksSelf(uitext.LocaleFrom(ctx)))
	}
	return nil
}

type Authors interface {
	ContentAuthorFor(ctx context.Context, c social.Caller, t social.Target) (social.ContentAuthor, error)
}

type Reviews interface {
	GetReview(ctx context.Context, id uuid.UUID, viewerBuyerID ids.BuyerID) (review.Review, error)
}

type Messages interface {
	MessageParties(ctx context.Context, messageID uuid.UUID) (im.ConversationParties, error)
}

type Sources struct {
	Authors    Authors
	Reviews    Reviews
	Messages   Messages
	Identities Identities
}

func (s Sources) Complete() bool {
	return s.Authors != nil && s.Reviews != nil && s.Messages != nil && s.Identities.Buyers != nil && s.Identities.Stores != nil
}

type Ref struct {
	CommentID    string
	ForumEntryID string
	ReviewID     string
	MessageID    string
}

func (r Ref) set() int {
	n := 0
	for _, v := range []string{r.CommentID, r.ForumEntryID, r.ReviewID, r.MessageID} {
		if v != "" {
			n++
		}
	}
	return n
}

func (r Ref) socialTarget() (social.Target, error) {
	if r.ForumEntryID != "" {
		id, err := rpc.ParseUUID("forum_entry_id", r.ForumEntryID)
		return social.Target{Kind: social.TargetForumEntry, ID: id}, err
	}
	id, err := rpc.ParseUUID("comment_id", r.CommentID)
	return social.Target{Kind: social.TargetComment, ID: id}, err
}

func (s Sources) ResolveAuthor(ctx context.Context, c social.Caller, ref Ref) (social.ContentAuthor, error) {
	switch ref.set() {
	case 0:
		return social.ContentAuthor{}, rpc.DeveloperFieldError("source", "one of comment_id, forum_entry_id, review_id or message_id is required")
	case 1:
	default:
		return social.ContentAuthor{}, rpc.DeveloperFieldError("source", "only one of comment_id, forum_entry_id, review_id and message_id may be set")
	}
	var got social.ContentAuthor
	var err error
	switch {
	case ref.ReviewID != "":
		got, err = s.reviewAuthor(ctx, c, ref.ReviewID)
	case ref.MessageID != "":
		got, err = s.messageAuthor(ctx, c, ref.MessageID)
	default:
		var t social.Target
		if t, err = ref.socialTarget(); err != nil {
			return social.ContentAuthor{}, err
		}
		got, err = s.Authors.ContentAuthorFor(ctx, c, t)
	}
	if err != nil {
		return social.ContentAuthor{}, err
	}
	if !got.Found {
		return social.ContentAuthor{}, apperr.ForUser(apperr.KindNotFound, text.CommonContentNotFound(uitext.LocaleFrom(ctx)))
	}
	return got, nil
}

func (s Sources) reviewAuthor(ctx context.Context, c social.Caller, rawID string) (social.ContentAuthor, error) {
	id, err := rpc.ParseUUID("review_id", rawID)
	if err != nil {
		return social.ContentAuthor{}, err
	}
	if c.Store != nil {
		r, err := s.Reviews.GetReview(ctx, id, ids.BuyerID{})
		if apperr.KindOf(err) == apperr.KindNotFound {
			return social.ContentAuthor{}, nil
		}
		if err != nil {
			return social.ContentAuthor{}, err
		}
		return social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorBuyer, ID: r.BuyerID.UUID()}, StoreID: r.StoreID}, nil
	}
	r, err := s.Reviews.GetReview(ctx, id, c.BuyerID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return social.ContentAuthor{}, nil
	}
	if err != nil {
		return social.ContentAuthor{}, err
	}
	if r.Reply == nil {
		return social.ContentAuthor{}, nil
	}
	return social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorStore, ID: r.StoreID}, StoreID: r.StoreID}, nil
}

func (s Sources) messageAuthor(ctx context.Context, c social.Caller, rawID string) (social.ContentAuthor, error) {
	id, err := rpc.ParseUUID("message_id", rawID)
	if err != nil {
		return social.ContentAuthor{}, err
	}
	parties, err := s.Messages.MessageParties(ctx, id)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return social.ContentAuthor{}, nil
		}
		return social.ContentAuthor{}, err
	}
	if c.Store != nil {
		if parties.StoreID != c.Store.StoreID {
			return social.ContentAuthor{}, nil
		}
		return social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorBuyer, ID: parties.BuyerID.UUID()}, StoreID: parties.StoreID}, nil
	}
	if parties.BuyerID != c.BuyerID {
		return social.ContentAuthor{}, nil
	}
	return social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorStore, ID: parties.StoreID}, StoreID: parties.StoreID}, nil
}

type BuyerView struct {
	ID          ids.BuyerID
	Deleted     bool
	DisplayName string
	Avatar      *string
}

type BuyerDisplays interface {
	BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error)
}

func BuyerViews(ctx context.Context, d BuyerDisplays, buyerIDs []ids.BuyerID) (map[ids.BuyerID]BuyerView, error) {
	out := make(map[ids.BuyerID]BuyerView, len(buyerIDs))
	if len(buyerIDs) == 0 {
		return out, nil
	}
	rows, err := d.BatchDisplay(ctx, buyerIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		v := BuyerView{ID: r.BuyerID, Deleted: r.Deleted}
		if !r.Deleted {
			if r.DisplayName != nil {
				v.DisplayName = *r.DisplayName
			}
			v.Avatar = r.Avatar
		}
		out[r.BuyerID] = v
	}
	for _, id := range buyerIDs {
		if _, ok := out[id]; !ok {
			out[id] = BuyerView{ID: id, Deleted: true}
		}
	}
	return out, nil
}

func LiveBuyer(ctx context.Context, d BuyerDisplays, buyerID ids.BuyerID) error {
	views, err := BuyerViews(ctx, d, []ids.BuyerID{buyerID})
	if err != nil {
		return err
	}
	if views[buyerID].Deleted {
		return apperr.ForUser(apperr.KindNotFound, text.BlocksBuyerNotFound(uitext.LocaleFrom(ctx)))
	}
	return nil
}

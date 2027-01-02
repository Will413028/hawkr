package write

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyers interface {
	RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
}

type Stores interface {
	RequireNotRetired(ctx context.Context, storeID ids.StoreID) error

	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type Deps struct {
	DB     *db.DB
	Buyers Buyers
	Stores Stores
	NewID  func() uuid.UUID
	Now    func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func checkIDs(storeID ids.StoreID, buyerID ids.BuyerID) error {
	if storeID.IsZero() || buyerID.IsZero() {
		return fmt.Errorf("crm：店家 %s 或買家 %s 不可為空", storeID, buyerID)
	}
	return nil
}

func customerNotFound(ctx context.Context) error {
	return model.WithReason(apperr.ForUser(apperr.KindNotFound, text.CrmCustomerNotFound(uitext.LocaleFrom(ctx))), model.ReasonCustomerNotFound)
}

func tagNotFound(ctx context.Context) error {
	return model.WithReason(apperr.ForUser(apperr.KindNotFound, text.CrmTagNotFound(uitext.LocaleFrom(ctx))), model.ReasonTagNotFound)
}

func (s *Service) requireStore(ctx context.Context, storeID ids.StoreID, notFound func(context.Context) error) error {
	if err := s.d.Stores.RequireNotRetired(ctx, storeID); err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return notFound(ctx)
		}
		return err
	}
	return s.authorize(ctx, storeID)
}

func (s *Service) authorize(ctx context.Context, storeID ids.StoreID) error {
	st, err := s.d.Stores.Store(ctx, storeID)
	if err != nil {
		return err
	}
	return seller.Authorize(uitext.LocaleFrom(ctx), st, model.RequiredCapability)
}

func (s *Service) requireCustomerParties(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) error {
	if err := s.d.Buyers.RequireNotClosed(ctx, buyerID); err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return customerNotFound(ctx)
		}
		return err
	}
	return s.requireStore(ctx, storeID, customerNotFound)
}

func nameTaken(ctx context.Context) error {
	return model.WithReason(apperr.DeveloperOnly(apperr.KindAlreadyExists, "a tag with this name already exists in the store"), model.ReasonTagNameTaken)
}

func NormalizeTagName(ctx context.Context, name string) (string, error) {
	n := trimtext.Trim(name)
	if r := utf8.RuneCountInString(n); r < 1 || r > model.MaxTagNameRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.CrmTagNameInvalid(uitext.LocaleFrom(ctx), text.CrmTagNameInvalidArgs{Max: model.MaxTagNameRunes})).On("Name")
	}
	return n, nil
}

func withTags(ctx context.Context, q *store.Queries, c model.Customer) (model.Customer, error) {
	tags, err := q.ListCustomerTags(ctx, store.ListCustomerTagsParams{StoreID: c.StoreID, BuyerIds: []uuid.UUID{c.BuyerID.UUID()}})
	if err != nil {
		return model.Customer{}, err
	}
	c.Tags = []model.Tag{}
	for _, t := range tags {
		c.Tags = append(c.Tags, model.Tag{ID: t.ID, Name: t.Name})
	}
	return c, nil
}

func findCustomer(ctx context.Context, q *store.Queries, storeID ids.StoreID, buyerID ids.BuyerID) (model.Customer, error) {
	r, err := q.GetCustomer(ctx, store.GetCustomerParams{StoreID: storeID.UUID(), BuyerID: buyerID.UUID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Customer{}, customerNotFound(ctx)
	}
	if err != nil {
		return model.Customer{}, err
	}
	return model.Customer{
		StoreID: storeID, BuyerID: ids.From[ids.BuyerID](r.BuyerID), Type: model.CustomerType(r.CustomerType),
		TotalSpent: r.TotalSpent, Currency: r.Currency, OrderCount: r.OrderCount, FirstOrderAt: r.FirstOrderAt,
	}, nil
}

func (s *Service) annotate(ctx context.Context, q *store.Queries, storeID ids.StoreID, buyerID ids.BuyerID) (model.Customer, error) {
	c, err := findCustomer(ctx, q, storeID, buyerID)
	if err != nil {
		return model.Customer{}, err
	}
	return c, q.InsertCustomer(ctx, store.InsertCustomerParams{StoreID: storeID, BuyerID: buyerID, Now: s.d.Now().UTC()})
}

func (s *Service) SetCustomerType(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, t model.CustomerType) (model.Customer, error) {
	if err := checkIDs(storeID, buyerID); err != nil {
		return model.Customer{}, err
	}
	if !t.Valid() {
		return model.Customer{}, apperr.ForUser(apperr.KindInvalidInput, text.CrmCustomerTypeInvalid(uitext.LocaleFrom(ctx))).On("CustomerType")
	}
	var out model.Customer
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.requireCustomerParties(ctx, storeID, buyerID); err != nil {
			return err
		}
		q := s.q(ctx)
		c, err := s.annotate(ctx, q, storeID, buyerID)
		if err != nil {
			return err
		}
		if err := q.SetCustomerType(ctx, store.SetCustomerTypeParams{
			CustomerType: string(t), Now: s.d.Now().UTC(), StoreID: storeID, BuyerID: buyerID,
		}); err != nil {
			return err
		}
		c.Type = t
		out, err = withTags(ctx, q, c)
		return err
	})
	return out, err
}

func (s *Service) CreateTag(ctx context.Context, storeID ids.StoreID, name string) (model.Tag, error) {
	if storeID.IsZero() {
		return model.Tag{}, fmt.Errorf("crm：店家 %s 不可為空", storeID)
	}
	n, err := NormalizeTagName(ctx, name)
	if err != nil {
		return model.Tag{}, err
	}
	tag := model.Tag{ID: ids.New[ids.CustomerTagID](s.d.NewID), Name: n}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.requireStore(ctx, storeID, tagNotFound); err != nil {
			return err
		}
		if err := q.LockStoreTags(ctx, storeID.UUID()); err != nil {
			return err
		}
		if err := s.checkStoreCap(ctx, q, storeID, 1); err != nil {
			return err
		}
		rows, err := q.InsertTag(ctx, store.InsertTagParams{ID: tag.ID, StoreID: storeID, Name: n, Now: s.d.Now().UTC()})
		if err != nil {
			return err
		}
		if rows == 0 {
			return nameTaken(ctx)
		}
		return nil
	})
	if err != nil {
		return model.Tag{}, err
	}
	return tag, nil
}

func (s *Service) checkStoreCap(ctx context.Context, q *store.Queries, storeID ids.StoreID, adding int) error {
	count, err := q.CountStoreTags(ctx, storeID)
	if err != nil {
		return err
	}
	if count+int64(adding) > model.MaxTagsPerStore {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the store has reached its tag limit"), model.ReasonStoreTagLimit)
	}
	return nil
}

func (s *Service) RenameTag(ctx context.Context, storeID ids.StoreID, tagID ids.CustomerTagID, name string) (model.Tag, error) {
	if storeID.IsZero() {
		return model.Tag{}, fmt.Errorf("crm：店家 %s 不可為空", storeID)
	}
	n, err := NormalizeTagName(ctx, name)
	if err != nil {
		return model.Tag{}, err
	}
	var out model.Tag
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.requireStore(ctx, storeID, tagNotFound); err != nil {
			return err
		}
		if err := q.LockStoreTags(ctx, storeID.UUID()); err != nil {
			return err
		}
		r, err := q.RenameTag(ctx, store.RenameTagParams{Name: n, Now: s.d.Now().UTC(), StoreID: storeID, ID: tagID})
		if errors.Is(err, pgx.ErrNoRows) {
			return tagNotFound(ctx)
		}
		if err != nil {
			return err
		}
		out = model.Tag{ID: r.ID, Name: r.Name}
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "tags_store_name_key" {
		return model.Tag{}, nameTaken(ctx)
	}
	return out, err
}

func (s *Service) DeleteTag(ctx context.Context, storeID ids.StoreID, tagID ids.CustomerTagID) error {
	if storeID.IsZero() {
		return fmt.Errorf("crm：店家 %s 不可為空", storeID)
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.requireStore(ctx, storeID, tagNotFound); err != nil {
			return err
		}
		if err := q.LockStoreTags(ctx, storeID.UUID()); err != nil {
			return err
		}
		rows, err := q.DeleteTag(ctx, store.DeleteTagParams{StoreID: storeID, ID: tagID})
		if err != nil {
			return err
		}
		if rows == 0 {
			return tagNotFound(ctx)
		}
		return nil
	})
}

func (s *Service) AddCustomerTags(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, names []string) (model.Customer, error) {
	if err := checkIDs(storeID, buyerID); err != nil {
		return model.Customer{}, err
	}
	if len(names) == 0 || len(names) > model.MaxTagsPerCall {
		return model.Customer{}, apperr.ForUser(apperr.KindInvalidInput, text.CrmTagNamesInvalid(uitext.LocaleFrom(ctx), text.CrmTagNamesInvalidArgs{Max: model.MaxTagsPerCall})).On("Names")
	}
	uniq := make([]string, 0, len(names))
	for i, raw := range names {
		n, err := NormalizeTagName(ctx, raw)
		if err != nil {
			var e *apperr.Error
			if errors.As(err, &e) {
				return model.Customer{}, e.ForwardAsInvalidInput(e.ViolationFor(apperr.IndexedField("Names", i)))
			}
			return model.Customer{}, err
		}
		if !slices.Contains(uniq, n) {
			uniq = append(uniq, n)
		}
	}
	var out model.Customer
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.requireCustomerParties(ctx, storeID, buyerID); err != nil {
			return err
		}
		customer, err := s.annotate(ctx, q, storeID, buyerID)
		if err != nil {
			return err
		}
		customerType, err := q.LockCustomer(ctx, store.LockCustomerParams{StoreID: storeID, BuyerID: buyerID})
		if err != nil {
			return err
		}
		customer.Type = model.CustomerType(customerType)
		if err := q.LockStoreTags(ctx, storeID.UUID()); err != nil {
			return err
		}
		existing, err := q.ListTagIDsByNames(ctx, store.ListTagIDsByNamesParams{StoreID: storeID, Names: uniq})
		if err != nil {
			return err
		}
		tagByName := make(map[string]ids.CustomerTagID, len(uniq))
		for _, t := range existing {
			tagByName[t.Name] = t.ID
		}
		var missing []string
		for _, n := range uniq {
			if _, ok := tagByName[n]; !ok {
				missing = append(missing, n)
			}
		}
		if err := s.checkStoreCap(ctx, q, storeID, len(missing)); err != nil {
			return err
		}
		tagIDs := make([]ids.CustomerTagID, 0, len(uniq))
		for _, n := range uniq {
			if id, ok := tagByName[n]; ok {
				tagIDs = append(tagIDs, id)
			}
		}
		linked, err := q.CountCustomerTagsAmong(ctx, store.CountCustomerTagsAmongParams{StoreID: storeID, BuyerID: buyerID, TagIds: ids.UUIDs(tagIDs)})
		if err != nil {
			return err
		}
		have, err := q.CountCustomerTags(ctx, store.CountCustomerTagsParams{StoreID: storeID, BuyerID: buyerID})
		if err != nil {
			return err
		}
		if have+int64(len(uniq))-linked > model.MaxTagsPerCustomer {
			return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the customer has reached its tag limit"), model.ReasonCustomerTagLimit)
		}
		now := s.d.Now().UTC()
		for _, n := range missing {
			id := ids.New[ids.CustomerTagID](s.d.NewID)
			rows, err := q.InsertTag(ctx, store.InsertTagParams{ID: id, StoreID: storeID, Name: n, Now: now})
			if err != nil {
				return err
			}
			if rows == 0 {
				return fmt.Errorf("crm：標籤 %q 在持有店家鎖時被別人建立", n)
			}
			tagIDs = append(tagIDs, id)
		}
		if _, err = q.InsertCustomerTags(ctx, store.InsertCustomerTagsParams{StoreID: storeID, BuyerID: buyerID, TagIds: ids.UUIDs(tagIDs), Now: now}); err != nil {
			return err
		}
		out, err = withTags(ctx, q, customer)
		return err
	})
	return out, err
}

func (s *Service) RemoveCustomerTag(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, tagID ids.CustomerTagID) (model.Customer, error) {
	if err := checkIDs(storeID, buyerID); err != nil {
		return model.Customer{}, err
	}
	var out model.Customer
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.requireCustomerParties(ctx, storeID, buyerID); err != nil {
			return err
		}
		q := s.q(ctx)
		if _, err := q.DeleteCustomerTag(ctx, store.DeleteCustomerTagParams{StoreID: storeID, BuyerID: buyerID, TagID: tagID}); err != nil {
			return err
		}
		c, err := findCustomer(ctx, q, storeID, buyerID)
		if err != nil {
			return err
		}
		out, err = withTags(ctx, q, c)
		return err
	})
	return out, err
}

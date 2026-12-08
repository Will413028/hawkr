package eventwire

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

var (
	ErrUnsetStoreID = errors.New("eventwire: store_id 未設定（事件 payload 漏填或 issuer 未載入）")
	ErrUnsetBuyerID = errors.New("eventwire: buyer_id 未設定（事件 payload 漏填或 document/complaint 未載入）")
)

type StoreID struct {
	v   string
	set bool
}

func StoreIDOf(issuer domain.Issuer) StoreID {
	if issuer.ID == 0 {
		return StoreID{}
	}
	return StoreID{v: strconv.FormatInt(issuer.IssuerRefID, 10), set: true}
}

func (s StoreID) String() string { return s.v }

func (s StoreID) MarshalJSON() ([]byte, error) {
	if !s.set {
		return nil, ErrUnsetStoreID
	}
	return json.Marshal(s.v)
}

type BuyerID struct {
	v   string
	set bool
}

func BuyerIDOfDocument(doc domain.Document) BuyerID {
	if doc.ID == 0 {
		return BuyerID{}
	}
	if doc.RecipientType != codemeta.InvoiceRecipientTypeBuyer.Value || doc.RecipientRefID == nil {
		return BuyerID{set: true}
	}
	return BuyerID{v: strconv.FormatInt(*doc.RecipientRefID, 10), set: true}
}

func BuyerIDOfComplaint(c domain.Complaint) BuyerID {
	if c.ID == 0 {
		return BuyerID{}
	}
	return BuyerID{v: strconv.FormatInt(c.ComplainantBuyerID, 10), set: true}
}

func (b BuyerID) String() string { return b.v }

func (b BuyerID) MarshalJSON() ([]byte, error) {
	if !b.set {
		return nil, ErrUnsetBuyerID
	}
	return json.Marshal(b.v)
}

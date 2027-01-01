package rpc

import (
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var (
	ErrNotChatParty = errors.New("httpapi/rpc：呼叫者不是這段對話的一方")

	ErrBothChatParties = errors.New("httpapi/rpc：呼叫者同時是對話的買家方與店家方")
)

func ChatPartyOf(buyerID ids.BuyerID, store *seller.Store, parties im.ConversationParties) (im.Party, error) {
	isBuyer := !buyerID.IsZero() && parties.BuyerID == buyerID
	isStore := store != nil && parties.StoreID == store.StoreID
	switch {
	case isBuyer && isStore:
		return im.Party{}, ErrBothChatParties
	case isBuyer:
		return im.Party{Kind: im.PartyBuyer, BuyerID: buyerID}, nil
	case isStore:
		return im.Party{Kind: im.PartyStore, Store: store}, nil
	}
	return im.Party{}, ErrNotChatParty
}

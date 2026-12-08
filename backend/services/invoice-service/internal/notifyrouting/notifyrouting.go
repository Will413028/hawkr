package notifyrouting

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"go.uber.org/zap"
)

const KeyStoreID = "store_id"

const KeyNotifySellerAccountID = "notify_seller_account_id"

const UnresolvedAccountID = "0"

type SellerAccountResolver interface {
	ResolveSellerAccountID(ctx context.Context, storeID int64) (int64, error)
}

func Apply(ctx context.Context, raw []byte, sellers SellerAccountResolver, log *zap.Logger) ([]byte, error) {
	if log == nil {
		log = zap.NewNop()
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("notifyrouting: unmarshal payload: %w", err)
	}
	if _, already := payload[KeyNotifySellerAccountID]; already {
		return raw, nil
	}

	accountID := UnresolvedAccountID
	raw2, present := payload[KeyStoreID]
	switch {
	case !present:
		log.Warn("invoice.ob.store_id_absent",
			zap.String("impact", "賣家向通知 100% 不會送達；買家向不受影響"),
			zap.String("likely_cause", "payload 欄名不是 snake_case，或新增的事件型別漏了 store_id"))
	default:
		storeID, perr := ParseStringID(raw2)
		switch {
		case perr != nil:
			log.Warn("invoice.ob.store_id_unparseable",
				zap.Any(KeyStoreID, raw2), zap.Error(perr))
		default:
			resolved, rerr := sellers.ResolveSellerAccountID(ctx, storeID)
			if rerr != nil {
				log.Warn("invoice.ob.seller_account_unresolved",
					zap.Int64(KeyStoreID, storeID),
					zap.String("impact", "賣家向通知不會送達；買家向不受影響"), zap.Error(rerr))
			} else {
				accountID = FormatID(resolved)
			}
		}
	}
	payload[KeyNotifySellerAccountID] = accountID

	out, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("notifyrouting: remarshal payload: %w", err)
	}
	return out, nil
}

func ParseStringID(raw any) (int64, error) {
	switch v := raw.(type) {
	case string:
		if v == "" {
			return 0, fmt.Errorf("empty id string")
		}
		return strconv.ParseInt(v, 10, 64)
	case float64:
		id := int64(v)
		if float64(id) != v {
			return 0, fmt.Errorf("float64 %v is not an exact int64 (TSID precision already lost)", v)
		}
		return id, nil
	default:
		return 0, fmt.Errorf("unsupported id type %T", raw)
	}
}

func FormatID(v int64) string { return strconv.FormatInt(v, 10) }

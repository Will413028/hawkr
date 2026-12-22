package audit

import (
	"encoding/json"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

func toAuditLog(l store.DelegationAdminOperationAuditLog) model.AuditLog {
	return model.AuditLog{
		ID:                    l.ID,
		SessionID:             l.SessionID,
		Actor:                 model.DelegationActor{AdminID: l.ActorAdminID, DisplayName: l.ActorDisplayName},
		Target:                model.DelegationTarget{StoreID: l.TargetStoreID, SellerAccountID: l.TargetSellerAccountID, StoreName: l.TargetStoreName},
		Origin:                model.AuditOrigin(l.Origin),
		Capability:            model.Capability(l.Capability),
		Action:                model.AuditAction(l.Action),
		ResourceType:          model.AuditResourceType(l.ResourceType),
		ResourceID:            l.ResourceID,
		ResourceName:          l.ResourceName,
		Result:                model.AuditResult(l.Result),
		FailureReason:         l.FailureReason,
		RequestID:             l.RequestID,
		CorrelationID:         l.CorrelationID,
		ResourceVersionBefore: l.ResourceVersionBefore,
		ResourceVersionAfter:  l.ResourceVersionAfter,
		ChangedFields:         decodeChangedFields(l.ChangedFields),
		UserAgent:             l.UserAgent,
		RiskLevel:             model.RiskLevel(l.RiskLevel),
		CreatedAt:             l.CreatedAt,
		ConfirmedAt:           l.ConfirmedAt,
	}
}

type storedChangedField struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func encodeChangedFields(fs []model.ChangedField) ([]byte, error) {
	if len(fs) == 0 {
		return nil, nil
	}
	out := make([]storedChangedField, len(fs))
	for i, f := range fs {
		out[i] = storedChangedField(f)
	}
	return json.Marshal(out)
}

func decodeChangedFields(raw []byte) []model.ChangedField {
	if len(raw) == 0 {
		return nil
	}
	var stored []storedChangedField
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil
	}
	var out []model.ChangedField
	for _, f := range stored {
		if f.Field != "" {
			out = append(out, model.ChangedField(f))
		}
	}
	return out
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

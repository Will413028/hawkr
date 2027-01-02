package buyermeasure

import (
	"bytes"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"testing"
	"time"
	"uuid"
)

func TestRequestHashCoversEveryRequestField(t *testing.T) {
	endsAt := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	caseID := ids.New[ids.CaseID](uuid.NewV7)
	base := CreateInput{BuyerID: idfixture.Buyer(1), Kind: Restriction, Category: "SPAM", Severity: "LOW", Statement: "理由"}
	for name, change := range map[string]func(*CreateInput){
		"buyer":        func(in *CreateInput) { in.BuyerID = idfixture.Buyer(2) },
		"kind":         func(in *CreateInput) { in.Kind = Suspension },
		"category":     func(in *CreateInput) { in.Category = "FRAUD" },
		"severity":     func(in *CreateInput) { in.Severity = "HIGH" },
		"statement":    func(in *CreateInput) { in.Statement = "別的理由" },
		"ends at":      func(in *CreateInput) { in.Period.EndsAt = &endsAt },
		"until lifted": func(in *CreateInput) { in.Period.UntilLifted = true },
		"case":         func(in *CreateInput) { in.CaseID = &caseID },
	} {
		changed := base
		change(&changed)
		if bytes.Equal(requestHash(base), requestHash(changed)) {
			t.Errorf("%s 不同的請求要有不同的雜湊", name)
		}
	}
}

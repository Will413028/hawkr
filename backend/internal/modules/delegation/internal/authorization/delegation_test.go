package authorization

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAuthorizationDisplayNamesMissingAdmins(t *testing.T) {
	approverID, revokerID := idfixture.Admin(7), idfixture.Admin(8)
	row := store.DelegationSellerDelegationAuthorization{ApprovedByAdminID: approverID, RevokedByAdminID: &revokerID}
	got := toDelegationAuthorization(row, nil, time.Time{})
	if got.ApprovedByDisplayName != "" || got.RevokedByDisplayName != nil {
		t.Fatalf("缺少管理員時 = %+v", got)
	}
	admins := map[uuid.UUID]identity.Admin{
		approverID: {Email: "approver@example.test"},
		revokerID:  {Email: "revoker@example.test"},
	}
	got = toDelegationAuthorization(row, admins, time.Time{})
	if got.ApprovedByDisplayName != "approver@example.test" || got.RevokedByDisplayName == nil || *got.RevokedByDisplayName != "revoker@example.test" {
		t.Fatalf("存在管理員時 = %+v", got)
	}
}

func TestRefundGrantsNeedTheSellersConsent(t *testing.T) {
	refund := []model.Capability{model.CapabilityOrdersRead, model.CapabilityOrdersRefund}
	cases := []struct {
		source  model.AuthorizationSource
		caps    []model.Capability
		allowed bool
	}{
		{model.AuthorizationContract, refund, true},
		{model.AuthorizationTicket, refund, true},
		{model.AuthorizationPlatformPolicy, refund, false},
		{model.AuthorizationPlatformPolicy, []model.Capability{model.CapabilityOrdersRead}, true},
	}
	for _, c := range cases {
		err := validateAuthorizationChange(model.DelegationAuthorizationChange{
			StoreID: idfixture.Store(1), Source: c.source, SourceReference: "CT-2026-001", OperationReason: "店家要求", Capabilities: c.caps,
		})
		if c.allowed {
			if err != nil {
				t.Errorf("%s %v：%v", c.source, c.caps, err)
			}
			continue
		}
		if d, ok := model.DelegationDenialOf(err); !ok || d.Denial != model.DenialInvalidCommand {
			t.Errorf("%s %v 應該被拒絕：%v", c.source, c.caps, err)
		}
	}
}

func TestValidateAuthorizationChange(t *testing.T) {
	good := model.DelegationAuthorizationChange{
		StoreID: idfixture.Store(1), Source: model.AuthorizationContract, SourceReference: "CT-2026-001", OperationReason: "合約簽署",
		Capabilities: []model.Capability{model.CapabilityProductsRead},
	}
	if err := validateAuthorizationChange(good); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*model.DelegationAuthorizationChange){
		"店家":     func(c *model.DelegationAuthorizationChange) { c.StoreID = ids.StoreID{} },
		"依據":     func(c *model.DelegationAuthorizationChange) { c.Source = "email" },
		"編號太短":   func(c *model.DelegationAuthorizationChange) { c.SourceReference = "C-1" },
		"編號沒有數字": func(c *model.DelegationAuthorizationChange) { c.SourceReference = "CONTRACT" },
		"理由是空的":  func(c *model.DelegationAuthorizationChange) { c.OperationReason = "" },
		"理由太長":   func(c *model.DelegationAuthorizationChange) { c.OperationReason = strings.Repeat("理", 201) },
		"沒有能力":   func(c *model.DelegationAuthorizationChange) { c.Capabilities = nil },
		"不認得的能力": func(c *model.DelegationAuthorizationChange) { c.Capabilities = []model.Capability{"orders.refund"} },
		"重複的能力": func(c *model.DelegationAuthorizationChange) {
			c.Capabilities = []model.Capability{"POSTS_READ", "POSTS_READ"}
		},
		"超過十個的能力數": func(c *model.DelegationAuthorizationChange) {
			c.Capabilities = append(model.Capabilities(), "POSTS_READ")
		},
	}
	for name, mut := range bad {
		c := good
		mut(&c)
		if d, ok := model.DelegationDenialOf(validateAuthorizationChange(c)); !ok || d.Denial != model.DenialInvalidCommand {
			t.Errorf("%s 應該是 9260", name)
		}
	}
}

package characterize

import (
	"net/http"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
)

type Auth struct {
	Providers identity.Providers
	Tokens    map[Caller]string
}

func DevAuth(t *testing.T) Auth {
	t.Helper()
	d, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := d.AdminToken("dev_characterize_admin")
	if err != nil {
		t.Fatal(err)
	}
	return Auth{
		Providers: identity.Providers{Admin: d.Admins()},
		Tokens:    map[Caller]string{Admin: admin},
	}
}

func GrantAdminOwner(t *testing.T, m *identity.Module, adminToken string) {
	t.Helper()
	ctx := t.Context()
	a, err := m.Authenticate(ctx, adminToken)
	if err != nil {
		t.Fatalf("認證管理員：%v", err)
	}
	_, err = m.GrantAdminRole(ctx, identity.AdminRoleChangeInput{
		AdminID: a.Principal.AdminID, Role: adminperm.RoleOwner, Reason: "測試的管理員", Source: identity.AdminRoleSourceCLI,
	})
	if err != nil {
		t.Fatalf("授予 OWNER：%v", err)
	}
}

func Bearer(tokens map[Caller]string) func(Caller, http.Header) {
	return func(c Caller, h http.Header) {
		if v := tokens[c]; v != "" {
			h.Set("Authorization", "Bearer "+v)
		}
	}
}

func BuyerSession(t *testing.T, m *identity.Module) string {
	t.Helper()
	_, tok, err := m.DevNewSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

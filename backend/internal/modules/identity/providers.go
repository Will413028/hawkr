package identity

import (
	"crypto/rsa"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/provider"
)

type AccessConfig = model.AccessConfig

type DevAuth = provider.DevAuth

const DevAdminIssuer = provider.DevAdminIssuer

type (
	WebLogin       = provider.WebLogin
	WebLoginConfig = provider.WebLoginConfig
	WebEndpoints   = provider.WebEndpoints
)

func NewWebLogin(cfg WebLoginConfig) (*WebLogin, error) { return provider.NewWebLogin(cfg) }

type (
	AppLogin       = provider.AppLogin
	AppLoginConfig = provider.AppLoginConfig
)

func NewAppLogin(cfg AppLoginConfig) (*AppLogin, error) { return provider.NewAppLogin(cfg) }

type AdminVerifier = provider.AdminVerifier

type Providers struct {
	Admin *AdminVerifier
}

func adminOf(v *AdminVerifier) model.AdminVerifier {
	if !v.Configured() {
		return nil
	}
	return v
}

func NewAccess(cfg AccessConfig) (*AdminVerifier, error) { return provider.NewAccess(cfg) }

func NewDevAdmin(key *rsa.PublicKey, now func() time.Time) (*AdminVerifier, error) {
	return provider.NewDevAdmin(key, now)
}

func NewDevAuth(key *rsa.PrivateKey) (*DevAuth, error) { return provider.NewDevAuth(key) }

package provider

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"strings"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jws"
	"github.com/lestrrat-go/jwx/v3/jwt"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
)

type DevAuth struct {
	key    *rsa.PrivateKey
	admins model.AdminVerifier
	now    func() time.Time
}

func NewDevAuth(key *rsa.PrivateKey) (*DevAuth, error) {
	if key == nil {
		var err error
		if key, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			return nil, err
		}
	}
	admins, err := NewDevAdmin(&key.PublicKey, nil)
	if err != nil {
		return nil, err
	}
	return &DevAuth{key: key, admins: admins, now: time.Now}, nil //nolint:forbidigo // assigns the clock dependency without calling it
}

func (d *DevAuth) Admins() model.AdminVerifier { return d.admins }

const devTokenTTL = 24 * time.Hour

func (d *DevAuth) AdminToken(user string) (string, error) {
	return d.sign(DevAdminIssuer, user)
}

func (d *DevAuth) sign(issuer, user string) (string, error) {
	var audience []string
	if issuer == DevAdminIssuer {
		audience = []string{devAdminAudience}
	}
	tok, err := signDevToken(d.key, issuer, user, devTokenTTL, d.now(), audience...)
	if err != nil {
		return "", fmt.Errorf("identity：%w", err)
	}
	return tok, nil
}

const devUserPrefix = "dev_"

func signDevToken(key *rsa.PrivateKey, issuer, userID string, ttl time.Duration, now time.Time, audience ...string) (string, error) {
	if !strings.HasPrefix(userID, devUserPrefix) {
		return "", fmt.Errorf("dev 使用者的 ID 要以 %s 開頭", devUserPrefix)
	}
	tok := jwt.New()
	tok.Options().Enable(jwt.FlattenAudience)
	for name, value := range map[string]any{"iss": issuer, "sub": userID, "iat": now.Unix(), "nbf": now.Add(-time.Minute).Unix(), "exp": now.Add(ttl).Unix(), "email": userID + "@dev.localhost", "name": userID} {
		if err := tok.Set(name, value); err != nil {
			return "", err
		}
	}
	if len(audience) > 0 {
		if err := tok.Set("aud", audience); err != nil {
			return "", err
		}
	}
	headers := jws.NewHeaders()
	if err := headers.Set(jws.TypeKey, "JWT"); err != nil {
		return "", err
	}
	raw, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256(), key, jws.WithProtectedHeaders(headers)))
	return string(raw), err
}

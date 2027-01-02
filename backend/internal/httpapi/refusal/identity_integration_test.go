//go:build integration

package refusal_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	identityApp    = "identity.v1.IdentityAppService"
	identityPublic = "identity.v1.IdentityPublicService"
)

func identityCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(identityApp, "LinkIdentity", "id_token"):       linkIdentityCase,
		key(identityApp, "RevokeSession", "session_id"):    revokeSessionCase,
		key(identityPublic, "ExchangeIdToken", "id_token"): exchangeIDTokenCase,
	}
}

func (w *world) loginNonce(t *testing.T) string {
	t.Helper()
	res, err := w.identityPublic.IssueAppLoginNonce(context.Background(), as(actor{}, &pb.IssueAppLoginNonceRequest{}))
	return ok(t, res, err).GetNonce()
}

func (w *world) identitiesOf(accounts ...ids.AccountID) func(t *testing.T) string {
	selections := []selection{}
	for _, account := range accounts {
		selections = append(selections,
			from("identity.account_identities WHERE account_id = $1", account),
			from("identity.sessions WHERE account_id = $1", account))
	}
	return w.snapshot(selections...)
}

func linkIdentityCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	subject := "link-" + nonce()
	aNonce, bNonce := w.loginNonce(t), w.loginNonce(t)
	token := w.idp.issue(subject, aNonce)
	link := func(who actor, idToken, loginNonce string) error {
		_, err := w.identity.LinkIdentity(context.Background(), as(who, &pb.LinkIdentityRequest{
			Provider: pb.LoginProvider_LOGIN_PROVIDER_GOOGLE, IdToken: idToken, Nonce: loginNonce,
		}))
		return err
	}
	return probe{
		target: token, absent: "idtoken-" + nonce(),
		as: func(_ *testing.T, sent string) (proto.Message, error) {
			return &pb.LinkIdentityResponse{}, link(b, sent, bNonce)
		},
		owner: func(t *testing.T) {
			if err := link(a, token, aNonce); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.identitiesOf(a.account),
		secrets:  []string{subject},
	}
}

func revokeSessionCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	if _, err := w.stack.Identity.DevSession(context.Background(), a.account); err != nil {
		t.Fatal(err)
	}
	sessions, err := w.stack.Identity.ListSessions(context.Background(), a.account)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("甲要有兩個 session：%d %v", len(sessions), err)
	}
	current, err := w.stack.Identity.Authenticate(context.Background(), a.token)
	if err != nil {
		t.Fatal(err)
	}
	other := sessions[0].ID
	if other == current.Session.ID {
		other = sessions[1].ID
	}
	revoke := func(who actor, id string) (proto.Message, error) {
		return reply(w.identity.RevokeSession(context.Background(), as(who, &pb.RevokeSessionRequest{SessionId: id})))
	}
	return probe{
		target: other.String(), absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return revoke(b, sent) },
		owner: func(t *testing.T) {
			if _, err := revoke(a, other.String()); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.identitiesOf(a.account),
	}
}

func exchangeIDTokenCase(t *testing.T, w *world) probe {
	subject := "exchange-" + nonce()
	aNonce, bNonce := w.loginNonce(t), w.loginNonce(t)
	token := w.idp.issue(subject, aNonce)
	exchange := func(idToken, loginNonce string) (proto.Message, error) {
		return reply(w.identityPublic.ExchangeIdToken(context.Background(), as(actor{}, &pb.ExchangeIdTokenRequest{
			Provider: pb.LoginProvider_LOGIN_PROVIDER_GOOGLE, IdToken: idToken, Nonce: loginNonce,
		})))
	}
	linked := func(t *testing.T) string {
		t.Helper()
		return w.text(t, "SELECT count(*)::text FROM identity.account_identities WHERE subject = $1", subject)
	}
	return probe{
		target: token, absent: "idtoken-" + nonce(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return exchange(sent, bNonce) },
		owner: func(t *testing.T) {
			if _, err := exchange(token, aNonce); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
			if got := linked(t); got != "1" {
				t.Fatalf("甲登入後的登入身分 = %s 筆", got)
			}
		},
		snapshot: linked,
		secrets:  []string{subject},
	}
}

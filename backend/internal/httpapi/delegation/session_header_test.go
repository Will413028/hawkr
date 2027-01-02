package delegation

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
)

type noSuchSession struct {
	Sessions
	asked []ids.DelegationSessionID
}

func (s *noSuchSession) OwnDelegationSession(ctx context.Context, id ids.DelegationSessionID, _ ids.AdminID) (moddelegation.DelegationSession, error) {
	s.asked = append(s.asked, id)
	return moddelegation.DelegationSession{}, moddelegation.DenySessionNotFound(ctx)
}

func TestAMalformedSessionHeaderIsTheSameDenialAsAMissingSession(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(41)})
	sessions := &noSuchSession{}
	deny := func(raw string) error {
		header := http.Header{}
		header.Set(DelegationSessionHeader, raw)
		_, err := Authorize(ctx, sessions, moddelegation.DelegatedMethod{}, header)
		return err
	}
	id := ids.New[ids.DelegationSessionID](uuid.NewV7)
	missing := deny(id.String())
	if len(sessions.asked) != 1 || sessions.asked[0] != id {
		t.Fatalf("合法的 ID 要查工作階段：%v", sessions.asked)
	}
	for _, raw := range []string{"", "9", "2701445588392001", "not-a-uuid", "{" + id.String() + "}", "urn:uuid:" + id.String(), strings.ReplaceAll(id.String(), "-", "")} {
		err := deny(raw)
		var denial *moddelegation.DelegationError
		if !errors.As(err, &denial) || denial.Denial != moddelegation.DenialSessionNotFound || err.Error() != missing.Error() || errsentence.Of(err) != errsentence.Of(missing) {
			t.Errorf("%q：%v，預期與不存在的工作階段相同：%v", raw, err, missing)
		}
	}
	if len(sessions.asked) != 1 {
		t.Fatalf("格式不對的 ID 不查工作階段：%v", sessions.asked)
	}
}

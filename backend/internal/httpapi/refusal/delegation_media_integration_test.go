//go:build integration

package refusal_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	delegationpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1"
	mediapb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1alpha1"
)

const (
	delegationApp = "delegation.v1alpha1.DelegationAppService"
	mediaApp      = "media.v1alpha1.MediaAppService"
)

func delegationCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(delegationApp, "ListMyDelegationActions", "session_id"): func(t *testing.T, w *world) probe {
			a, b := w.merchant(t), w.merchant(t)
			session := newUUID()
			code := "OPS-" + strings.ToUpper(nonce()) + "0"
			reference := "CASE-1-" + nonce()
			w.exec(t, `INSERT INTO delegation.delegated_operation_sessions (id, display_code, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id,
				target_store_name, reason_code, case_reference, capabilities, issued_at, expires_at, last_active_at, ended_at, end_reason, status, create_request_id, create_correlation_id)
				VALUES ($1, $2, '00000000-0000-7000-8000-000000000007', '營運', $3, $4, '測試店', 'SELLER_REQUEST', $5, ARRAY['PRODUCTS_READ'], now() - interval '10 minutes', now() + interval '10 minutes',
				now() - interval '5 minutes', now() - interval '1 minute', 'ENDED_BY_OPERATOR', 'ACTIVE', $6, $6)`,
				session, code, a.store, a.account, reference, newUUID())
			list := func(who actor, id string) (proto.Message, error) {
				return reply(w.delegationApp().ListMyDelegationActions(context.Background(), as(who, &delegationpb.ListMyDelegationActionsRequest{SessionId: id})))
			}
			return probe{
				target: session, absent: newUUID(),
				as: func(_ *testing.T, sent string) (proto.Message, error) { return list(b, sent) },
				owner: func(t *testing.T) {
					_, err := list(a, session)
					ownerOK(t, err)
				},
				snapshot: w.snapshot(from("delegation.delegated_operation_sessions WHERE target_store_id = $1", a.store)),
				secrets:  []string{code, reference},
			}
		},
	}
}

func uploadCase(call func(w *world, who actor, token string) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.customer(t), w.merchant(t)
		checksum := []byte(nonce() + "0000")
		begun, err := w.mediaApp().BeginUpload(context.Background(), as(a, &mediapb.BeginUploadRequest{
			Size: 1024, ContentType: "image/png", Md5: base64.StdEncoding.EncodeToString(checksum),
		}))
		token := ok(t, begun, err).GetStagedToken()
		id := w.text(t, "SELECT id::text FROM media.staged_uploads WHERE uploader_account_id = $1", a.account)
		return probe{
			target: token, absent: unknownToken(token),
			as: func(_ *testing.T, sent string) (proto.Message, error) { return call(w, b, sent) },
			owner: func(t *testing.T) {
				_, err := call(w, a, token)
				ownerOK(t, err)
			},
			snapshot: w.snapshot(from("media.staged_uploads WHERE uploader_account_id = $1", a.account)),
			secrets:  []string{id},
		}
	}
}

func mediaCases() map[string]caseSetup {
	ctx := context.Background()
	return map[string]caseSetup{
		key(mediaApp, "CompleteUpload", "staged_token"): uploadCase(func(w *world, who actor, token string) (proto.Message, error) {
			return reply(w.mediaApp().CompleteUpload(ctx, as(who, &mediapb.CompleteUploadRequest{StagedToken: token})))
		}),
		key(mediaApp, "GetUpload", "staged_token"): uploadCase(func(w *world, who actor, token string) (proto.Message, error) {
			return reply(w.mediaApp().GetUpload(ctx, as(who, &mediapb.GetUploadRequest{StagedToken: token})))
		}),
	}
}

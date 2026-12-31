//go:build integration

package refusal_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1/notificationv1alpha1connect"
)

const notificationApp = "notification.v1alpha1.NotificationAppService"

func notificationCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(notificationApp, "BatchDeleteInboxItems", "ids"): batchDeleteInboxCase,
		key(notificationApp, "DeleteDeviceToken", "token"):   deleteDeviceTokenCase,
		key(notificationApp, "MarkInboxItemRead", "id"):      markInboxReadCase,
	}
}

func (w *world) notifications() notificationv1alpha1connect.NotificationAppServiceClient {
	return notificationv1alpha1connect.NewNotificationAppServiceClient(w.http, w.base)
}

func (w *world) inboxCase(t *testing.T, call func(who actor, id string) (proto.Message, error)) probe {
	t.Helper()
	a, b := w.customer(t), w.customer(t)
	id := newUUID()
	w.exec(t, `INSERT INTO notification.inbox_items (id, account_id, audience, type, params, occurred_at, created_at, updated_at)
		VALUES ($1, $2, 'BUYER', 'test_push', '{}', now(), now(), now())`, id, a.account)
	return probe{
		target: id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent) },
		owner: func(t *testing.T) {
			_, err := call(a, id)
			succeeds(t, err)
		},
		snapshot: w.snapshot(from("notification.inbox_items WHERE account_id = $1", a.account)),
	}
}

func markInboxReadCase(t *testing.T, w *world) probe {
	return w.inboxCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.notifications().MarkInboxItemRead(context.Background(), as(who, &pb.MarkInboxItemReadRequest{Id: id})))
	})
}

func batchDeleteInboxCase(t *testing.T, w *world) probe {
	return w.inboxCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.notifications().BatchDeleteInboxItems(context.Background(), as(who, &pb.BatchDeleteInboxItemsRequest{Ids: []string{id}})))
	})
}

func deleteDeviceTokenCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.customer(t)
	token := "device-" + nonce()
	registered, err := w.notifications().RegisterDeviceToken(context.Background(), as(a, &pb.RegisterDeviceTokenRequest{Token: token, App: pb.NotificationApp_NOTIFICATION_APP_BUYER_APP}))
	ok(t, registered, err)
	remove := func(who actor, sent string) (proto.Message, error) {
		return reply(w.notifications().DeleteDeviceToken(context.Background(), as(who, &pb.DeleteDeviceTokenRequest{Token: sent})))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return remove(b, sent) },
		owner: func(t *testing.T) {
			_, err := remove(a, token)
			succeeds(t, err)
		},
		snapshot: w.snapshot(from("notification.device_tokens WHERE account_id = $1", a.account)),
	}
}

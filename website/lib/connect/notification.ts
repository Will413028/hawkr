import { createClient } from "@connectrpc/connect";
import { NotificationAppService } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { authedTransport, streamTransport } from "./transport";

export function notificationAppClient() {
	return createClient(NotificationAppService, authedTransport());
}

export function notificationStreamClient() {
	return createClient(NotificationAppService, streamTransport());
}

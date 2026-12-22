import { createClient } from "@connectrpc/connect";
import { OrderingAppService } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { authedTransport } from "./transport";

export function orderingAppClient() {
	return createClient(OrderingAppService, authedTransport());
}

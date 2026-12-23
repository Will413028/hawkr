import { createClient, type Transport } from "@connectrpc/connect";
import { OrderingAppService } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { authedTransport } from "./transport";

export function orderingAppClient(transport: Transport = authedTransport()) {
	return createClient(OrderingAppService, transport);
}

import { createClient } from "@connectrpc/connect";
import { CartAppService } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { authedTransport } from "./transport";

export function cartAppClient() {
	return createClient(CartAppService, authedTransport());
}

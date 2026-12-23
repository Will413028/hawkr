import { createClient, type Transport } from "@connectrpc/connect";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { authedTransport } from "./transport";

export function sellerAppClient(transport: Transport = authedTransport()) {
	return createClient(SellerAppService, transport);
}

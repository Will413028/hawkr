import { createClient } from "@connectrpc/connect";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { authedTransport } from "./transport";

export function sellerAppClient() {
	return createClient(SellerAppService, authedTransport());
}

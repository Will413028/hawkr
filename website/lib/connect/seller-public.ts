import { createClient } from "@connectrpc/connect";
import { SellerPublicService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	optionalAuthTransport,
	type PublicTransportOptions,
	publicTransport,
} from "./transport";

export function sellerPublicClient(opts?: PublicTransportOptions) {
	return createClient(SellerPublicService, publicTransport(opts));
}

export function sellerBeaconClient(opts?: PublicTransportOptions) {
	return createClient(SellerPublicService, optionalAuthTransport(opts));
}

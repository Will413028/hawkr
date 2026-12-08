import { createClient } from "@connectrpc/connect";
import { BuyerProcurementAppService } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { authedTransport, streamTransport } from "./transport";

export function buyerProcurementClient() {
	return createClient(BuyerProcurementAppService, authedTransport());
}

export function buyerProcurementStreamClient() {
	return createClient(BuyerProcurementAppService, streamTransport());
}

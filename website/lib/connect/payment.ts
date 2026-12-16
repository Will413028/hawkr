import { createClient } from "@connectrpc/connect";
import { PaymentAppService } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { authedTransport } from "./transport";

export function paymentAppClient() {
	return createClient(PaymentAppService, authedTransport());
}

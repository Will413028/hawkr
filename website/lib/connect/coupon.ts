import { createClient } from "@connectrpc/connect";
import { CouponAppService } from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { authedTransport } from "./transport";

export function couponAppClient() {
	return createClient(CouponAppService, authedTransport());
}

import { createClient } from "@connectrpc/connect";
import {
	CouponAppService,
	CouponPublicService,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { authedTransport, optionalAuthTransport } from "./transport";

export function couponPublicClient() {
	return createClient(CouponPublicService, optionalAuthTransport());
}

export function couponAppClient() {
	return createClient(CouponAppService, authedTransport());
}

import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { describe, expect, it } from "vitest";
import { checkoutFailure } from "./failure";

const denied = (reason?: ErrorReason) =>
	new ConnectError(
		"x",
		Code.PermissionDenied,
		undefined,
		reason === undefined
			? []
			: [
					{
						desc: ErrorInfoSchema,
						value: { reason: ErrorReason[reason], domain: "hawkr" },
					},
				],
	);

describe("checkoutFailure", () => {
	it("treats a restricted buyer as a definite rejection", () => {
		expect(checkoutFailure(denied(ErrorReason.BUYER_RESTRICTED)).rejected).toBe(
			true,
		);
	});

	it("keeps every other permission denial an unknown outcome", () => {
		expect(checkoutFailure(denied()).rejected).toBe(false);
		expect(checkoutFailure(denied(ErrorReason.SELLER_SUSPENDED)).rejected).toBe(
			false,
		);
	});
});

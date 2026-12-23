import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { describe, expect, it } from "vitest";
import { afterSaleFailure } from "./after-sale-error";

const failure = (reason: string, metadata: Record<string, string> = {}) =>
	afterSaleFailure(
		new ConnectError(reason, Code.FailedPrecondition, undefined, [
			{
				desc: ErrorInfoSchema,
				value: { reason, domain: "hawkr", metadata },
			},
		]),
	);

describe("after-sale error reasons", () => {
	it("maps the reasons the screens react to", () => {
		expect(failure("AFTER_SALE_STATUS_INVALID").kind).toBe("changed");
		expect(failure("ORDER_STATUS_INVALID").kind).toBe("changed");
		expect(failure("AFTER_SALE_ALREADY_OPEN").kind).toBe("alreadyOpen");
		expect(failure("AFTER_SALE_NOT_ALLOWED").kind).toBe("notAllowed");
	});

	it("reads the earliest report time", () => {
		expect(
			failure("NOT_RECEIVED_TOO_EARLY", {
				reportableAt: "2026-12-30T00:00:00Z",
			}),
		).toEqual({
			kind: "tooEarly",
			reportableAt: new Date("2026-12-30T00:00:00Z"),
		});
	});

	it("treats a lost response as an unknown result", () => {
		expect(
			afterSaleFailure(new ConnectError("gone", Code.Unavailable)).kind,
		).toBe("unknown");
	});
});

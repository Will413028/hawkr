import { describe, expect, it } from "vitest";
import { emptyAttempt, requestIdFor } from "./request-id";

describe("request id across resends", () => {
	const ids = () => {
		let n = 0;
		return () => `id-${++n}`;
	};

	it("keeps the key while the content is unchanged and renews it when it changes", () => {
		const attempt = emptyAttempt();
		const next = ids();
		const input = { orderNo: "O1", amount: BigInt(60), reason: "損壞" };
		expect(requestIdFor(attempt, input, next)).toBe("id-1");
		expect(requestIdFor(attempt, { ...input }, next)).toBe("id-1");
		expect(requestIdFor(attempt, { ...input, amount: BigInt(61) }, next)).toBe(
			"id-2",
		);
		expect(
			requestIdFor(
				attempt,
				{ ...input, amount: BigInt(61), reason: "缺件" },
				next,
			),
		).toBe("id-3");
	});
});

import { describe, expect, it } from "vitest";
import { isResend, requestIdFor } from "../src/connect/request-id";

describe("requestIdFor", () => {
	let n = 0;
	const next = () => `id-${++n}`;

	it("keeps the id while the content key is unchanged", () => {
		const first = requestIdFor(null, "a", next);
		expect(requestIdFor(first, "a", next)).toBe(first);
		expect(isResend(first, "a")).toBe(true);
	});

	it("takes a new id when the content key changes", () => {
		const first = requestIdFor(null, "a", next);
		const second = requestIdFor(first, "b", next);
		expect(second.id).not.toBe(first.id);
		expect(second.key).toBe("b");
		expect(isResend(first, "b")).toBe(false);
		expect(isResend(null, "a")).toBe(false);
	});
});

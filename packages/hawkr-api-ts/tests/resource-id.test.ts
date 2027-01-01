import { describe, expect, it } from "vitest";
import { isResourceId } from "../src/proto/resource-id";

describe("isResourceId", () => {
	it.each(["1", "42", "01920000-0000-7000-8000-000000000001"])(
		"accepts %s",
		(value) => {
			expect(isResourceId(value)).toBe(true);
		},
	);

	it.each(["", " ", "a b", "../1", "1/2", "1?x=1", "a".repeat(65)])(
		"refuses %j",
		(value) => {
			expect(isResourceId(value)).toBe(false);
		},
	);
});

import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vitest";
import { shouldTeardownPrivateCache, teardownPrivateCache } from "./teardown";

const HOME_COLLECTION_KEY = [
	"home",
	"collection",
	"en",
	"collection-1",
	"first-page",
] as const;

describe("shouldTeardownPrivateCache — identity transition table", () => {
	it("does NOT tear down on the first identity landing (guest/none → account) [#281]", () => {
		expect(shouldTeardownPrivateCache(undefined, "123")).toBe(false);
	});

	it("does NOT tear down on the same-account backfill event (account → same account) [#259]", () => {
		expect(shouldTeardownPrivateCache("123", "123")).toBe(false);
	});

	it("tears down on a real account switch (A → B)", () => {
		expect(shouldTeardownPrivateCache("123", "456")).toBe(true);
	});

	it("tears down on logout (account → guest)", () => {
		expect(shouldTeardownPrivateCache("123", undefined)).toBe(true);
	});

	it("regression guard: the pre-#281 bare inequality wrongly fired on first landing", () => {
		const preFixDecision = 123 !== undefined;
		expect(preFixDecision).toBe(true);
		expect(shouldTeardownPrivateCache(undefined, "123")).toBe(false);
	});
});

describe("teardownPrivateCache — effect on the public home collection query", () => {
	function seedHomeCollection(qc: QueryClient) {
		qc.setQueryData(HOME_COLLECTION_KEY, { products: [1] });
	}

	it("first landing keeps the home collection query [#281]", async () => {
		const qc = new QueryClient();
		seedHomeCollection(qc);
		if (shouldTeardownPrivateCache(undefined, "123")) {
			await teardownPrivateCache(qc);
		}
		expect(qc.getQueryData(HOME_COLLECTION_KEY)).toEqual({ products: [1] });
	});

	it("real account switch removes the home collection query", async () => {
		const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
		const qc = new QueryClient();
		seedHomeCollection(qc);
		if (shouldTeardownPrivateCache("123", "456")) {
			await teardownPrivateCache(qc);
		}
		expect(qc.getQueryData(HOME_COLLECTION_KEY)).toBeUndefined();
		expect(warn).toHaveBeenCalledWith(
			"[auth] private cache purged on identity change",
			expect.objectContaining({ removedNamespaces: ["home"] }),
		);
		warn.mockRestore();
	});

	it("keeps the identity-free products cache across a teardown", async () => {
		vi.spyOn(console, "warn").mockImplementation(() => {});
		const qc = new QueryClient();
		qc.setQueryData(["products", "list"], { records: [1] });
		qc.setQueryData(HOME_COLLECTION_KEY, { x: 1 });
		await teardownPrivateCache(qc);
		expect(qc.getQueryData(["products", "list"])).toEqual({ records: [1] });
		expect(qc.getQueryData(HOME_COLLECTION_KEY)).toBeUndefined();
		vi.restoreAllMocks();
	});
});

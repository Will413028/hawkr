// @vitest-environment jsdom

import { Code, ConnectError } from "@connectrpc/connect";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { checkFavorite, toggleFavorite } from "../favorites/repo";
import { toggleFollow } from "../follow/repo";

const fetchMock = vi.fn();
beforeEach(() => {
	vi.stubGlobal("fetch", fetchMock);
	vi.stubGlobal("localStorage", { getItem: () => null });
	fetchMock.mockReset();
	fetchMock.mockImplementation(async () => new Response(null, { status: 401 }));
});
afterEach(() => {
	vi.unstubAllGlobals();
});

it("checkFavorite rejects unauthenticated Connect response", async () => {
	await expect(checkFavorite("123")).rejects.toMatchObject({
		code: Code.Unauthenticated,
	});
	expect(fetchMock).toHaveBeenCalledTimes(1);
});
for (const collected of [false, true]) {
	it(`toggleFavorite ${collected ? "DELETE" : "POST"} rejects write network failure`, async () => {
		fetchMock
			.mockResolvedValueOnce(
				new Response(JSON.stringify({ favorited: collected }), {
					headers: { "Content-Type": "application/json" },
				}),
			)
			.mockRejectedValue(new TypeError("offline"));
		await expect(toggleFavorite("123")).rejects.toBeInstanceOf(ConnectError);
		expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(2);
		expect(fetchMock.mock.calls[1][1].method).toBe("POST");
		expect(String(fetchMock.mock.calls[1][0])).toContain(
			collected ? "/RemoveFavorite" : "/AddFavorite",
		);
	});
}

for (const [name, read] of [
	["toggleFavorite", () => toggleFavorite("123")],
	["toggleFollow", () => toggleFollow("123")],
] as const) {
	it(`${name} surfaces a failed read without mutating`, async () => {
		fetchMock.mockRejectedValue(new TypeError("offline"));
		await expect(read()).rejects.toThrow("offline");
		expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(2);
		expect(
			fetchMock.mock.calls.every(([, init]) => init.method === "GET"),
		).toBe(true);
	});
}

import { afterEach, describe, expect, it, vi } from "vitest";
import { apiClient, authedFetch } from "./client";
import {
	DelegatedRuntimeTransportError,
	enterDelegatedRuntime,
	isDelegatedRuntime,
} from "./delegated-runtime";

const release: (() => void)[] = [];

afterEach(() => {
	while (release.length > 0) release.pop()?.();
	vi.unstubAllGlobals();
});

function enter() {
	vi.stubGlobal("window", {
		location: {
			pathname: "/adm/0196a2b0-0000-7000-8000-000000000001/products",
		},
	});
	release.push(enterDelegatedRuntime());
}

describe("delegated runtime transport guard", () => {
	it("throws for apiClient.authed and never reaches the network", async () => {
		const fetchSpy = vi.fn();
		vi.stubGlobal("fetch", fetchSpy);
		enter();
		expect(isDelegatedRuntime()).toBe(true);
		await expect(apiClient.authed.get("/sellers/me")).rejects.toBeInstanceOf(
			DelegatedRuntimeTransportError,
		);
		await expect(authedFetch("/products")).rejects.toBeInstanceOf(
			DelegatedRuntimeTransportError,
		);
		expect(fetchSpy).not.toHaveBeenCalled();
	});

	it("leaves public reads alone — the workspace still renders public content", async () => {
		const fetchSpy = vi.fn(
			async () =>
				new Response(JSON.stringify({ code: 0, data: null }), {
					status: 200,
					headers: { "content-type": "application/json" },
				}),
		);
		vi.stubGlobal("fetch", fetchSpy);
		enter();
		await apiClient.public.get("/ping");
		expect(fetchSpy).toHaveBeenCalledTimes(1);
	});

	it("does not guard when the workspace never mounted", async () => {
		const fetchSpy = vi.fn(
			async () =>
				new Response(JSON.stringify({ code: 0, data: null }), {
					status: 200,
					headers: { "content-type": "application/json" },
				}),
		);
		vi.stubGlobal("fetch", fetchSpy);
		enterDelegatedRuntime()();
		expect(isDelegatedRuntime()).toBe(false);
		await apiClient.authed.get("/sellers/me");
		expect(fetchSpy).toHaveBeenCalledTimes(1);
	});
});

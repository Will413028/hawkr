import { createClient } from "@connectrpc/connect";
import { ContentPublicService } from "@hawkr/api/gen/hawkr/content/v1alpha1/content_pb";
import { IdentityAppService } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { afterEach, describe, expect, it, vi } from "vitest";
import { authedTransport, publicTransport } from "../connect/transport";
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

function stubJsonFetch() {
	const fetchSpy = vi.fn(
		async () =>
			new Response("{}", {
				status: 200,
				headers: { "content-type": "application/json" },
			}),
	);
	vi.stubGlobal("fetch", fetchSpy);
	return fetchSpy;
}

const session = () =>
	createClient(
		IdentityAppService,
		authedTransport({ locale: "zh-TW" }),
	).getSession({});

describe("delegated runtime transport guard", () => {
	it("throws for the authed transport and never reaches the network", async () => {
		const fetchSpy = stubJsonFetch();
		enter();
		expect(isDelegatedRuntime()).toBe(true);
		await expect(session()).rejects.toBeInstanceOf(
			DelegatedRuntimeTransportError,
		);
		expect(fetchSpy).not.toHaveBeenCalled();
	});

	it("leaves public reads alone — the workspace still renders public content", async () => {
		const fetchSpy = stubJsonFetch();
		enter();
		await createClient(
			ContentPublicService,
			publicTransport({ locale: "zh-TW" }),
		).listLiveBanners({});
		expect(fetchSpy).toHaveBeenCalledTimes(1);
	});

	it("does not guard when the workspace never mounted", async () => {
		const fetchSpy = stubJsonFetch();
		enterDelegatedRuntime()();
		expect(isDelegatedRuntime()).toBe(false);
		await session();
		expect(fetchSpy).toHaveBeenCalledTimes(1);
	});
});

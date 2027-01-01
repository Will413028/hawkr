import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { IdentityAppService } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { SellerPublicService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	afterEach,
	beforeAll,
	beforeEach,
	describe,
	expect,
	it,
	vi,
} from "vitest";
import { getEnv } from "@/lib/config/env";
import {
	authedTransport,
	optionalAuthTransport,
	publicTransport,
} from "../transport";

const fetchMock = vi.fn<typeof fetch>();

beforeAll(async () => {
	await import("@/lib/api/origin-auth.server");
});

beforeEach(() => {
	vi.useFakeTimers();
	fetchMock.mockImplementation(
		(_input, init) =>
			new Promise<Response>((_resolve, reject) => {
				const signal = init?.signal;
				if (signal?.aborted) reject(signal.reason);
				signal?.addEventListener("abort", () => reject(signal.reason));
			}),
	);
	vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
	fetchMock.mockReset();
});

const calls: Array<[string, (signal?: AbortSignal) => Promise<unknown>]> = [
	[
		"publicTransport",
		(signal) =>
			createClient(
				SellerPublicService,
				publicTransport({ locale: "zh-TW" }),
			).getStore({}, { signal }),
	],
	[
		"optionalAuthTransport",
		(signal) =>
			createClient(
				SellerPublicService,
				optionalAuthTransport({ locale: "zh-TW" }),
			).getStore({}, { signal }),
	],
	[
		"authedTransport",
		(signal) =>
			createClient(
				IdentityAppService,
				authedTransport({ locale: "zh-TW" }),
			).getSession({}, { signal }),
	],
];

function outcome(call: Promise<unknown>) {
	const state: { code?: Code } = {};
	void call.catch((err) => {
		state.code = ConnectError.from(err).code;
	});
	return state;
}

describe.each(calls)("%s unary on a hanging response", (_name, call) => {
	it("aborts at apiTimeoutMs, not before", async () => {
		const state = outcome(call());
		await vi.advanceTimersByTimeAsync(getEnv().apiTimeoutMs - 1);
		expect(fetchMock).toHaveBeenCalled();
		expect(state.code).toBeUndefined();
		await vi.advanceTimersByTimeAsync(1);
		expect(state.code).toBe(Code.DeadlineExceeded);
	});

	it("aborts when the caller's signal does", async () => {
		const controller = new AbortController();
		const state = outcome(call(controller.signal));
		await vi.advanceTimersByTimeAsync(0);
		expect(state.code).toBeUndefined();
		controller.abort();
		await vi.advanceTimersByTimeAsync(0);
		expect(state.code).toBe(Code.Canceled);
	});
});

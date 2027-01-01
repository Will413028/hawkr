import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";
import {
	Code,
	ConnectError,
	createClient,
	createRouterTransport,
	type Interceptor,
} from "@connectrpc/connect";
import { retryInterceptor } from "@hawkr/api/connect/retry";
import { ContentAdminService } from "@hawkr/api/gen/hawkr/admin/content/v1alpha1/content_pb";
import {
	adminTransport,
	sessionInterceptor,
} from "../src/lib/connect/transport";

function fakeAdmin(failures: Error[], interceptors: Interceptor[]) {
	let calls = 0;
	const handle = () => {
		calls++;
		if (calls <= failures.length) throw failures[calls - 1];
		return {};
	};
	const transport = createRouterTransport(
		(router) =>
			router.service(ContentAdminService, {
				listBanners: handle,
				deleteBanner: handle,
			}),
		{ transport: { interceptors } },
	);
	return {
		client: createClient(ContentAdminService, transport),
		calls: () => calls,
	};
}

const unavailable = () => new ConnectError("down", Code.Unavailable);

const unauthenticated = () => new ConnectError("gone", Code.Unauthenticated);

test("unauthenticated：通知 session 失效一次，錯誤照樣交給呼叫端，不重試", async () => {
	let expired = 0;
	const { client, calls } = fakeAdmin(
		[unauthenticated()],
		[
			sessionInterceptor(() => expired++),
			retryInterceptor({ sleep: async () => {} }),
		],
	);
	await assert.rejects(
		client.listBanners({}),
		(e: unknown) =>
			e instanceof ConnectError && e.code === Code.Unauthenticated,
	);
	assert.equal(expired, 1);
	assert.equal(calls(), 1);
});

test("其他錯誤與重試後成功的呼叫不當成 session 失效", async () => {
	let expired = 0;
	const interceptors = [
		sessionInterceptor(() => expired++),
		retryInterceptor({ sleep: async () => {}, jitter: () => 0 }),
	];
	await fakeAdmin([unavailable()], interceptors).client.listBanners({});
	await assert.rejects(
		fakeAdmin(
			[new ConnectError("no", Code.PermissionDenied)],
			interceptors,
		).client.deleteBanner({ id: "x" }),
	);
	assert.equal(expired, 0);
});

test("query 層不重試 Connect 的錯誤（transport 已依 D7 處理），舊 REST 的錯誤維持一次", async () => {
	const { shouldRetryQuery } = await import("../src/lib/query/client");
	assert.equal(
		shouldRetryQuery(0, new ConnectError("down", Code.Unavailable)),
		false,
	);
	assert.equal(shouldRetryQuery(0, new Error("REST 失敗")), true);
	assert.equal(shouldRetryQuery(1, new Error("REST 失敗")), false);
});

function hangingTransport(t: TestContext) {
	let requests = 0;
	const hang = ((_input: unknown, init?: RequestInit) =>
		new Promise<Response>((_resolve, reject) => {
			requests++;
			const signal = init?.signal;
			if (signal?.aborted) reject(signal.reason);
			signal?.addEventListener("abort", () => reject(signal.reason));
		})) as typeof fetch;
	t.mock.method(globalThis, "fetch", hang);
	return {
		client: createClient(ContentAdminService, adminTransport()),
		requests: () => requests,
	};
}

function outcome(call: Promise<unknown>) {
	const state: { code?: Code } = {};
	void call.catch((err) => {
		state.code = ConnectError.from(err).code;
	});
	return state;
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

test("回應掛住時 unary 在 10 秒中止，之前不中止", async (t) => {
	t.mock.timers.enable({ apis: ["setTimeout"] });
	const { client, requests } = hangingTransport(t);
	const state = outcome(client.listBanners({}));
	await settle();
	assert.equal(requests(), 1);
	t.mock.timers.tick(9_999);
	await settle();
	assert.equal(state.code, undefined);
	t.mock.timers.tick(1);
	await settle();
	assert.equal(state.code, Code.DeadlineExceeded);
});

test("呼叫端的 signal 中止掛住的 unary", async (t) => {
	t.mock.timers.enable({ apis: ["setTimeout"] });
	const { client } = hangingTransport(t);
	const controller = new AbortController();
	const state = outcome(client.listBanners({}, { signal: controller.signal }));
	await settle();
	assert.equal(state.code, undefined);
	controller.abort();
	await settle();
	assert.equal(state.code, Code.Canceled);
});

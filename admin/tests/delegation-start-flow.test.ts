import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type StartDelegationRequest,
	StartDelegationResponseSchema,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	Capability,
	DelegationReason,
	DelegationStatus,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	buildStartDelegationRequest,
	createRequestId,
} from "../src/features/delegated-operations/requests";
import {
	DelegationStartError,
	type StartFlowClient,
	startSession,
} from "../src/features/delegated-operations/start";
import { at, session, UUID_V4 } from "./fixtures/delegation-fixtures";

const NOW = timestampMs(at(2));
const deps = { now: () => NOW };

function request(): StartDelegationRequest {
	return buildStartDelegationRequest({
		requestId: createRequestId() ?? "",
		storeId: "2685914682",
		reason: DelegationReason.SELLER_REQUEST,
		caseReference: "HK-2026-0814",
		capabilities: [Capability.STOREFRONT_READ, Capability.STOREFRONT_WRITE],
		ttlSeconds: 600,
	});
}

function clientOf(started: ReturnType<typeof startedWith>) {
	const calls = { start: [] as StartDelegationRequest[] };
	const client: StartFlowClient = {
		startDelegation: async (req) => {
			calls.start.push(req);
			return started;
		},
	};
	return { client, calls };
}

function startedWith(init: Parameters<typeof session>[0] = {}) {
	return create(StartDelegationResponseSchema, { session: session(init) });
}

test("開始代行只送 start（UUIDv4 request_id），不讀摘要或列表", async () => {
	const { client, calls } = clientOf(startedWith());
	const started = await startSession(client, request(), deps);
	assert.equal(started.session.id, "0196a2b0-0000-7000-8000-000000000001");
	assert.match(calls.start[0].requestId, UUID_V4);
	assert.equal(calls.start.length, 1);
});

test("start 回應與請求對不上：整個擋下", async () => {
	for (const response of [
		create(StartDelegationResponseSchema, {}),
		startedWith({ target: { storeId: "999" } }),
		startedWith({ capabilities: [Capability.PRODUCTS_DELETE] }),
		startedWith({ reason: DelegationReason.CONTENT_GOVERNANCE }),
		startedWith({ status: DelegationStatus.REVOKED }),
		startedWith({ expireTime: at(60) }),
	]) {
		const { client } = clientOf(response);
		await assert.rejects(
			startSession(client, request(), deps),
			(error: unknown) =>
				error instanceof DelegationStartError &&
				error.code === "INVALID_DELEGATED_OPERATION_CONTRACT",
		);
	}
});

test("工作區網址是設定的網域加工作階段 ID；沒設定或格式不對就不建立工作階段", async (t) => {
	const original = {
		origin: process.env.NEXT_PUBLIC_WORKSPACE_ORIGIN,
		mode: process.env.NODE_ENV,
	};
	const env = process.env as Record<string, string | undefined>;
	t.after(() => {
		env.NEXT_PUBLIC_WORKSPACE_ORIGIN = original.origin;
		env.NODE_ENV = original.mode;
		if (original.origin === undefined) delete env.NEXT_PUBLIC_WORKSPACE_ORIGIN;
		if (original.mode === undefined) delete env.NODE_ENV;
	});

	env.NEXT_PUBLIC_WORKSPACE_ORIGIN = "https://workspace.example";
	const { url } = await startSession(
		clientOf(startedWith()).client,
		request(),
		deps,
	);
	assert.equal(
		url,
		"https://workspace.example/adm/0196a2b0-0000-7000-8000-000000000001/products",
	);

	env.NODE_ENV = "production";
	for (const origin of [undefined, "workspace.example"]) {
		if (origin === undefined) delete env.NEXT_PUBLIC_WORKSPACE_ORIGIN;
		else env.NEXT_PUBLIC_WORKSPACE_ORIGIN = origin;
		const { client, calls } = clientOf(startedWith());
		await assert.rejects(
			startSession(client, request(), deps),
			(error: unknown) =>
				error instanceof DelegationStartError &&
				error.code === "WORKSPACE_ORIGIN_MISSING",
		);
		assert.equal(calls.start.length, 0);
	}
});

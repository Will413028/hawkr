import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type CreateDelegationHandoffRequest,
	CreateDelegationHandoffResponseSchema,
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
	fetchHandoffUrl,
	type StartFlowClient,
	startSession,
} from "../src/features/delegated-operations/start";
import { at, session, UUID_V4 } from "./fixtures/delegation-fixtures";

const URL_OK =
	"https://web.example.com/adm/enter?code=dhof_9tJ0mQx7Kd2ZfVb3Rn8sYuC1Ea6Ph4Lw5Ti0Og2NkJ8";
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

function clientOf(started: ReturnType<typeof startedWith>, url = URL_OK) {
	const calls = {
		start: [] as StartDelegationRequest[],
		handoff: [] as CreateDelegationHandoffRequest[],
	};
	const client: StartFlowClient = {
		startDelegation: async (req) => {
			calls.start.push(req);
			return started;
		},
		createDelegationHandoff: async (req) => {
			calls.handoff.push(req);
			return create(CreateDelegationHandoffResponseSchema, {
				handoffUrl: url,
			});
		},
	};
	return { client, calls };
}

function startedWith(init: Parameters<typeof session>[0] = {}) {
	return create(StartDelegationResponseSchema, { session: session(init) });
}

test("開始代行只送 start（UUIDv4 request_id），再用 session id 換交接網址，不讀摘要或列表", async () => {
	const { client, calls } = clientOf(startedWith());
	const started = await startSession(client, request(), deps);
	assert.equal(started.id, "7494008076136087552");
	assert.equal(calls.handoff.length, 0);
	assert.match(calls.start[0].requestId, UUID_V4);
	const url = await fetchHandoffUrl(client, started.id);
	assert.equal(url, URL_OK);
	assert.equal(calls.handoff[0].sessionId, "7494008076136087552");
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
		const { client, calls } = clientOf(response);
		await assert.rejects(
			startSession(client, request(), deps),
			(error: unknown) =>
				error instanceof DelegationStartError &&
				error.code === "INVALID_DELEGATED_OPERATION_CONTRACT",
		);
		assert.equal(calls.handoff.length, 0);
	}
});

test("交接網址是空的、不是 http(s)、或缺少 code：不得導向", async () => {
	for (const url of [
		"",
		"not a url",
		"javascript:alert(1)",
		"ftp://web.example.com/adm/enter?code=abc",
		"https://web.example.com/adm/enter",
		"https://web.example.com/adm/enter?code=",
	]) {
		const { client } = clientOf(startedWith(), url);
		await assert.rejects(
			fetchHandoffUrl(client, "7494008076136087552"),
			(error: unknown) =>
				error instanceof DelegationStartError &&
				error.code === "INVALID_DELEGATED_OPERATION_CONTRACT",
			url,
		);
	}
});

import assert from "node:assert/strict";
import test from "node:test";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { AuthorizationSource } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	AUDIT_PAGE_SIZE,
	buildAuditLogsRequest,
	buildGrantAuthorizationRequest,
	buildRevokeAuthorizationRequest,
	buildSessionsRequest,
	buildStartDelegationRequest,
	buildUpdateAuthorizationRequest,
	createRequestId,
	EMPTY_SESSION_FILTERS,
} from "../src/features/delegated-operations/requests";
import { at, UUID_V4 } from "./fixtures/delegation-fixtures";

test("稽核列表請求把動作、工作階段、管理員、店家、資源、結果與時間區間逐項帶進產生的請求", () => {
	const request = buildAuditLogsRequest(
		{
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			adminId: "2661027599",
			storeId: "2685914682",
			action: AuditAction.PRODUCT_DELETE,
			resourceType: AuditResourceType.PRODUCT,
			result: AuditResult.FAILED,
			dateFrom: "2026-12-01T08:00",
			dateTo: "2026-12-02T09:30",
		},
		"tok-2",
	);
	assert.equal(request.sessionId, "0196a2b0-0000-7000-8000-000000000001");
	assert.equal(request.adminId, "2661027599");
	assert.equal(request.storeId, "2685914682");
	assert.equal(request.action, AuditAction.PRODUCT_DELETE);
	assert.equal(request.resourceType, AuditResourceType.PRODUCT);
	assert.equal(request.result, AuditResult.FAILED);
	assert.equal(request.pageToken, "tok-2");
	assert.equal(request.pageSize, AUDIT_PAGE_SIZE);
	assert.ok(request.createTimeStart);
	assert.ok(request.createTimeEnd);
	assert.equal(
		timestampDate(request.createTimeStart).getTime(),
		new Date("2026-12-01T08:00").getTime(),
	);
	assert.equal(
		timestampDate(request.createTimeEnd).getTime(),
		new Date("2026-12-02T09:30").getTime(),
	);
});

test("稽核列表請求的空篩選不送出時間，也不把任何篩選當成已設定", () => {
	const request = buildAuditLogsRequest({}, "");
	assert.equal(request.sessionId, "");
	assert.equal(request.adminId, "");
	assert.equal(request.storeId, "");
	assert.equal(request.action, AuditAction.UNSPECIFIED);
	assert.equal(request.resourceType, AuditResourceType.UNSPECIFIED);
	assert.equal(request.result, AuditResult.UNSPECIFIED);
	assert.equal(request.createTimeStart, undefined);
	assert.equal(request.createTimeEnd, undefined);
	assert.equal(request.pageToken, "");
});

test("工作階段列表請求逐項帶進篩選與頁面 token", () => {
	const request = buildSessionsRequest(
		{
			adminId: "2661027599",
			storeId: "2685914682",
			displayCode: "OPS-1KXP05J5SRQPS",
			dateFrom: "2026-12-01T08:00",
			dateTo: "",
		},
		"tok-9",
		50,
	);
	assert.equal(request.adminId, "2661027599");
	assert.equal(request.storeId, "2685914682");
	assert.equal(request.displayCode, "OPS-1KXP05J5SRQPS");
	assert.equal(request.pageToken, "tok-9");
	assert.equal(request.pageSize, 50);
	assert.ok(request.issueTimeStart);
	assert.equal(request.issueTimeEnd, undefined);
	assert.equal(
		buildSessionsRequest(EMPTY_SESSION_FILTERS, "").issueTimeStart,
		undefined,
	);
});

test("request_id 是 UUIDv4，且每次產生都不同", () => {
	const ids = new Set<string>();
	for (let i = 0; i < 20; i += 1) {
		const id = createRequestId();
		assert.ok(id);
		assert.match(id, UUID_V4);
		ids.add(id);
	}
	assert.equal(ids.size, 20);
});

test("開始代行送 request_id，並帶出原因、案件編號、能力與選的時長", () => {
	const requestId = createRequestId() ?? "";
	const request = buildStartDelegationRequest({
		requestId,
		storeId: "2685914682",
		reason: DelegationReason.SELLER_REQUEST,
		caseReference: "HK-2026-0814",
		capabilities: [Capability.STOREFRONT_READ],
		ttlSeconds: 600,
	});
	assert.match(request.requestId, UUID_V4);
	assert.equal(request.requestId, requestId);
	assert.equal(request.storeId, "2685914682");
	assert.equal(request.reason, DelegationReason.SELLER_REQUEST);
	assert.equal(request.caseReference, "HK-2026-0814");
	assert.deepEqual(request.capabilities, [Capability.STOREFRONT_READ]);
	assert.equal(request.ttlSeconds, 600);
	assert.equal(
		buildStartDelegationRequest({
			requestId,
			storeId: "1",
			reason: DelegationReason.SELLER_REQUEST,
			caseReference: "x",
			capabilities: [],
		}).ttlSeconds,
		undefined,
	);
});

test("開通、調整、撤回授權各自帶自己的 request_id，內容原樣進請求", () => {
	const grantId = createRequestId() ?? "";
	const updateId = createRequestId() ?? "";
	const revokeId = createRequestId() ?? "";
	const scope = {
		storeId: "2685914682",
		source: AuthorizationSource.TICKET,
		sourceReference: "TK-2026-0042",
		capabilities: [Capability.PRODUCTS_READ, Capability.PRODUCTS_WRITE],
		effectiveUntil: at(30),
		operationReason: "協助上架",
	};
	const grant = buildGrantAuthorizationRequest({
		requestId: grantId,
		...scope,
	});
	const update = buildUpdateAuthorizationRequest({
		requestId: updateId,
		...scope,
	});
	const revoke = buildRevokeAuthorizationRequest({
		requestId: revokeId,
		storeId: "2685914682",
		reason: "合約終止",
	});
	assert.equal(grant.requestId, grantId);
	assert.equal(update.requestId, updateId);
	assert.equal(revoke.requestId, revokeId);
	for (const request of [grant, update, revoke]) {
		assert.match(request.requestId, UUID_V4);
	}
	assert.equal(new Set([grantId, updateId, revokeId]).size, 3);
	assert.equal(grant.source, AuthorizationSource.TICKET);
	assert.equal(grant.sourceReference, "TK-2026-0042");
	assert.deepEqual(update.capabilities, scope.capabilities);
	assert.equal(update.effectiveUntil, scope.effectiveUntil);
	assert.equal(update.operationReason, "協助上架");
	assert.equal(revoke.reason, "合約終止");
});

import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	Code,
	ConnectError,
	type ConnectRouter,
	createRouterTransport,
} from "@connectrpc/connect";
import {
	DelegationAdminService,
	type GetSessionSummaryRequest,
	type GrantAuthorizationRequest,
	type ListAuditLogsRequest,
	type ListSessionsRequest,
	PreflightDelegationResponseSchema,
	type RevokeAuthorizationRequest,
	type StartDelegationRequest,
	type UpdateAuthorizationRequest,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
	DelegationStatus,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	auditLog,
	authorization,
	CATALOG,
	session,
	UUID_V4,
} from "./fixtures/delegation-fixtures";
import {
	bodyText,
	buttonByText,
	byId,
	click,
	clickElement,
	dom,
	mount,
	navigation,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import { searchAndPick } from "./fixtures/search-select";

const h = React.createElement;
const doc = () => dom.window.document;

const AllAuditLogConsole = requireFromTest(
	"../src/features/delegated-operations/components/AllAuditLogConsole",
).default as unknown;
const SessionListConsole = requireFromTest(
	"../src/features/delegated-operations/components/SessionListConsole",
).default as unknown;
const SessionAuditConsole = requireFromTest(
	"../src/features/delegated-operations/components/SessionAuditConsole",
).default as unknown;
const DelegationAuthorizationDialog = requireFromTest(
	"../src/features/delegated-operations/components/DelegationAuthorizationDialog",
).default as unknown;
const DelegationAuthorizationRevokeDialog = requireFromTest(
	"../src/features/delegated-operations/components/DelegationAuthorizationRevokeDialog",
).default as unknown;
const OperationPreflightDialog = requireFromTest(
	"../src/features/delegated-operations/components/OperationPreflightDialog",
).default as unknown;
const MerchantOperationEntry = requireFromTest(
	"../src/features/delegated-operations/components/MerchantOperationEntry",
).default as unknown;

function pageOf(label: string, next: string, id: string) {
	return {
		auditLogs: [auditLog({ id, resourceName: label })],
		nextPageToken: next,
		totalSize: 45,
	};
}

const ADMIN_ID = "0199aaaa-0000-7000-8000-00000000000a";
const STORE_ID = "0199bbbb-0000-7000-8000-00000000000b";

function searchServices({ service }: ConnectRouter) {
	service(IdentityAdminService, {
		listAdmins: () => ({
			admins: [{ id: ADMIN_ID, email: "ops@example.test" }],
		}),
	});
	service(SellerAdminService, {
		batchGetStores: () => ({ stores: [] }),
		listStores: (req) =>
			req.status === StoreStatus.CLOSED
				? { stores: [] }
				: {
						stores: [{ store: { id: STORE_ID, storeName: "梨山盛花園" } }],
					},
	});
}

function auditTransport(requests: ListAuditLogsRequest[]) {
	return createRouterTransport((router) => {
		searchServices(router);
		const { service } = router;
		service(DelegationAdminService, {
			listAuditLogs: (req) => {
				requests.push(req);
				if (req.pageToken === "t2") return pageOf("第二頁資源", "t3", "2");
				if (req.pageToken === "t3") return pageOf("第三頁資源", "", "3");
				return pageOf("第一頁資源", "t2", "1");
			},
		});
	});
}

test("跨工作階段稽核：下一頁用 next_page_token，上一頁回到前一個 token，頁碼由堆疊深度算出", async () => {
	const requests: ListAuditLogsRequest[] = [];
	const view = mount(h(AllAuditLogConsole), auditTransport(requests));
	await view.render();
	assert.match(bodyText(), /第一頁資源/);
	assert.match(bodyText(), /第 1 \/ 3 頁（共 45 筆）/);
	assert.equal(buttonByText("上一頁")?.disabled, true);

	await click("下一頁");
	await until(() => bodyText().includes("第二頁資源"), "第二頁");
	assert.equal(requests[requests.length - 1].pageToken, "t2");
	assert.match(bodyText(), /第 2 \/ 3 頁/);

	await click("下一頁");
	await until(() => bodyText().includes("第三頁資源"), "第三頁");
	assert.equal(requests[requests.length - 1].pageToken, "t3");
	assert.equal(buttonByText("下一頁")?.disabled, true);

	await click("上一頁");
	await until(() => bodyText().includes("第二頁資源"), "回到第二頁");
	assert.match(bodyText(), /第 2 \/ 3 頁/);
	await click("上一頁");
	await until(() => bodyText().includes("第一頁資源"), "回到第一頁");
	assert.match(bodyText(), /第 1 \/ 3 頁/);
	assert.ok(
		requests.every((r) => ["", "t2", "t3"].includes(r.pageToken)),
		"請求只該帶堆疊上的 token",
	);
});

test("跨工作階段稽核：篩選逐項進產生的請求，且套用篩選回到第一頁的 token", async () => {
	const requests: ListAuditLogsRequest[] = [];
	const view = mount(h(AllAuditLogConsole), auditTransport(requests));
	await view.render();
	await click("下一頁");
	await until(() => bodyText().includes("第二頁資源"), "第二頁");

	const before = requests.length;
	await React.act(async () => {
		setValue(byId("adm-all-audit-actor"), "還沒選");
	});
	await click("套用");
	assert.equal(
		byId("adm-all-audit-actor-error").textContent,
		"請先從搜尋結果選擇，或清空搜尋文字",
	);
	assert.equal(dom.window.document.activeElement, byId("adm-all-audit-actor"));
	assert.equal(requests.length, before);
	await React.act(async () => {
		setValue(byId("adm-all-audit-actor"), "");
	});

	await searchAndPick("adm-all-audit-actor", "ops@", "ops@example.test");
	await searchAndPick("adm-all-audit-store", "梨山", "梨山盛花園");
	setValue(byId("adm-all-audit-resource"), String(AuditResourceType.PRODUCT));
	setValue(byId("adm-all-audit-result"), String(AuditResult.FAILED));
	setValue(byId("adm-all-audit-from"), "2026-12-01T08:00");
	setValue(byId("adm-all-audit-to"), "2026-12-02T09:30");
	await click("套用");
	await until(
		() => requests[requests.length - 1].storeId === STORE_ID,
		"套用後的請求",
	);
	const last = requests[requests.length - 1];
	assert.equal(last.adminId, ADMIN_ID);
	assert.equal(last.resourceType, AuditResourceType.PRODUCT);
	assert.equal(last.result, AuditResult.FAILED);
	assert.equal(last.pageToken, "");
	assert.equal(last.sessionId, "");
	assert.equal(last.action, AuditAction.UNSPECIFIED);
	assert.ok(last.createTimeStart && last.createTimeEnd);
	assert.equal(
		timestampDate(last.createTimeStart).getTime(),
		new Date("2026-12-01T08:00").getTime(),
	);
});

test("跨工作階段稽核：失敗的上游顯示伺服器文字，不是空列表", async () => {
	const transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			listAuditLogs: () => {
				throw new ConnectError("backend down", Code.Unavailable);
			},
		});
	});
	const view = mount(h(AllAuditLogConsole), transport);
	await view.render();
	assert.doesNotMatch(bodyText(), /平台上還沒有任何代行操作紀錄/);
	assert.ok(doc().querySelector(".adm-audit-notice[role='alert']"));
});

test("工作階段列表：列帶代號、店家、操作者、原因文案、能力文案與詳情連結；翻頁用 token", async () => {
	const requests: ListSessionsRequest[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			listSessions: (req) => {
				requests.push(req);
				if (req.pageToken === "s2") {
					return {
						sessions: [
							session({
								id: "0196a2b0-0000-7000-8000-000000000003",
								displayCode: "OPS-1KXP05J5SRQPT",
								target: { storeId: "2632049831", storeName: "陳記" },
								status: DelegationStatus.REVOKED,
							}),
						],
						nextPageToken: "",
						totalSize: 21,
					};
				}
				return {
					sessions: [session()],
					nextPageToken: "s2",
					totalSize: 21,
				};
			},
		});
	});
	const view = mount(h(SessionListConsole), transport);
	await view.render();
	const text = bodyText();
	for (const expected of [
		"OPS-1KXP05J5SRQPS",
		"梨山盛花園",
		"alexischen",
		"賣家請求（管理員記錄）",
		"查看店面內容、編輯店面內容",
		"進行中",
		"第 1 至 1 筆",
	]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.ok(
		doc().querySelector(
			'a[href="/admin/delegated-operations/0196a2b0-0000-7000-8000-000000000001"]',
		),
	);
	assert.equal(requests[0].pageSize, 20);
	assert.equal(requests[0].pageToken, "");

	await click("下一頁");
	await until(() => bodyText().includes("陳記"), "第二頁");
	assert.equal(requests[requests.length - 1].pageToken, "s2");
	assert.match(bodyText(), /已撤銷/);
	assert.match(bodyText(), /2 \/ 2/);
	await click("上一頁");
	await until(() => bodyText().includes("梨山盛花園"), "回到第一頁");
});

test("工作階段列表：查詢框的代號變成篩選、工作階段 ID 直接開詳情，篩選逐項進請求", async () => {
	const requests: ListSessionsRequest[] = [];
	const transport = createRouterTransport((router) => {
		searchServices(router);
		router.service(DelegationAdminService, {
			listSessions: (req) => {
				requests.push(req);
				return { sessions: [], nextPageToken: "", totalSize: 0 };
			},
		});
	});
	const view = mount(h(SessionListConsole), transport);
	await view.render();
	assert.match(bodyText(), /平台上還沒有任何代行工作階段/);

	setValue(byId("adm-audit-lookup"), "ops-1kxp05j5srqps");
	await click("查詢");
	await until(
		() => requests[requests.length - 1].displayCode === "OPS-1KXP05J5SRQPS",
		"代號篩選",
	);
	assert.match(bodyText(), /沒有符合的代行工作階段|只顯示工作階段代號/);

	const before = requests.length;
	await React.act(async () => {
		setValue(byId("adm-session-store"), "還沒選");
	});
	await click("套用篩選");
	assert.equal(
		byId("adm-session-store-error").textContent,
		"請先從搜尋結果選擇，或清空搜尋文字",
	);
	assert.equal(dom.window.document.activeElement, byId("adm-session-store"));
	assert.equal(requests.length, before);
	await React.act(async () => {
		setValue(byId("adm-session-store"), "");
	});

	await searchAndPick("adm-session-actor", "ops@", "ops@example.test");
	await searchAndPick("adm-session-store", "梨山", "梨山盛花園");
	setValue(byId("adm-session-date-from"), "2026-12-01T08:00");
	await click("套用篩選");
	await until(
		() => requests[requests.length - 1].storeId === STORE_ID,
		"套用篩選",
	);
	const last = requests[requests.length - 1];
	assert.equal(last.adminId, ADMIN_ID);
	assert.equal(last.displayCode, "OPS-1KXP05J5SRQPS");
	assert.ok(last.issueTimeStart);

	setValue(byId("adm-audit-lookup"), "0196a2b0-0000-7000-8000-000000000001");
	await click("查詢");
	assert.deepEqual(navigation.pushed, [
		"/admin/delegated-operations/0196a2b0-0000-7000-8000-000000000001",
	]);
});

test("單一工作階段稽核：失敗筆數與各動作筆數取自摘要，列表不顯示理由，動作篩選與工作階段 ID 進請求", async () => {
	const audits: ListAuditLogsRequest[] = [];
	const summaries: GetSessionSummaryRequest[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			getSessionSummary: (req) => {
				summaries.push(req);
				return {
					summary: {
						session: session(),
						durationSeconds: 327,
						operationCount: 2,
						riskOperationCount: 1,
						failedOperationCount: 3,
						actionCounts: [
							{ action: AuditAction.PRODUCT_DELETE, succeededCount: 2 },
						],
						auditRetentionDays: 730,
					},
				};
			},
			listAuditLogs: (req) => {
				audits.push(req);
				return {
					auditLogs: [auditLog({ resourceName: "梨山盛花園" })],
					nextPageToken: "",
					totalSize: 1,
				};
			},
		});
	});
	const view = mount(
		h(SessionAuditConsole, {
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
		}),
		transport,
	);
	await view.render();
	assert.equal(summaries[0].sessionId, "0196a2b0-0000-7000-8000-000000000001");
	assert.match(bodyText(), /OPS-1KXP05J5SRQPS/);
	assert.match(bodyText(), /成功 2 · 失敗 3/);
	assert.match(bodyText(), /更新店面資料/);
	assert.match(bodyText(), /成功操作明細刪除商品 2 項/);
	assert.doesNotMatch(bodyText(), /稽核狀態|未執行任何出貨或財務操作/);
	assert.equal(
		[...doc().querySelectorAll(".adm-audit-table th")].some(
			(th) => th.textContent === "理由",
		),
		false,
	);
	assert.equal(
		audits.some((r) => r.result === AuditResult.FAILED),
		false,
	);
	for (const request of audits) {
		assert.equal(request.sessionId, "0196a2b0-0000-7000-8000-000000000001");
	}

	setValue(byId("adm-audit-action"), String(AuditAction.PRODUCT_DELETE));
	setValue(byId("adm-audit-result"), String(AuditResult.SUCCEEDED));
	await until(
		() =>
			audits.some(
				(r) =>
					r.action === AuditAction.PRODUCT_DELETE &&
					r.result === AuditResult.SUCCEEDED,
			),
		"動作與結果篩選",
	);
});

function authTransport(captured: {
	grant: GrantAuthorizationRequest[];
	update: UpdateAuthorizationRequest[];
	revoke: RevokeAuthorizationRequest[];
}) {
	return createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			grantAuthorization: (req) => {
				captured.grant.push(req);
				return { authorization: authorization(), outcome: 1 };
			},
			updateAuthorization: (req) => {
				captured.update.push(req);
				return { authorization: authorization() };
			},
			revokeAuthorization: (req) => {
				captured.revoke.push(req);
				return {
					authorization: authorization(),
					alreadyRevoked: false,
					revokedSessionIds: [],
				};
			},
		});
	});
}

test("開通、調整、撤回授權各自送出自己的 request_id（UUIDv4）與表單內容", async () => {
	const captured = {
		grant: [] as GrantAuthorizationRequest[],
		update: [] as UpdateAuthorizationRequest[],
		revoke: [] as RevokeAuthorizationRequest[],
	};
	const saved: string[] = [];

	const grant = mount(
		h(DelegationAuthorizationDialog, {
			mode: "grant",
			storeId: "2685914682",
			storeName: "梨山盛花園",
			current: null,
			catalog: { capabilities: CATALOG },
			catalogLoading: false,
			onClose: () => {},
			onSaved: (m: string) => saved.push(m),
		}),
		authTransport(captured),
	);
	await grant.render({ settle: false });
	await clickElement(
		doc().querySelector('input[name="authorizationSource"]') as Element,
	);
	setValue(byId("adm-authorization-reference"), "CT-2026-0188");
	await clickElement(
		[...doc().querySelectorAll('input[type="checkbox"]')][1] as Element,
	);
	setValue(byId("adm-authorization-reason"), "協助上架");
	await click("開通授權");
	await until(() => captured.grant.length === 1, "開通請求");
	assert.deepEqual(saved, ["已開通代行授權。"]);
	await grant.unmount();

	const update = mount(
		h(DelegationAuthorizationDialog, {
			mode: "update",
			storeId: "2685914682",
			storeName: "梨山盛花園",
			current: authorization(),
			catalog: { capabilities: CATALOG },
			catalogLoading: false,
			onClose: () => {},
			onSaved: (m: string) => saved.push(m),
		}),
		authTransport(captured),
	);
	await update.render({ settle: false });
	setValue(byId("adm-authorization-reason"), "擴大範圍");
	await click("儲存授權範圍");
	await until(() => captured.update.length === 1, "調整請求");
	await update.unmount();

	const revoke = mount(
		h(DelegationAuthorizationRevokeDialog, {
			storeId: "2685914682",
			storeName: "梨山盛花園",
			authorization: authorization(),
			activeSessionCount: 0,
			onClose: () => {},
			onRevoked: (m: string) => saved.push(m),
		}),
		authTransport(captured),
	);
	await revoke.render({ settle: false });
	setValue(byId("adm-authorization-revoke-reason"), "合約終止");
	await click("撤回授權");
	await until(() => captured.revoke.length === 1, "撤回請求");

	const [g] = captured.grant;
	const [u] = captured.update;
	const [r] = captured.revoke;
	for (const request of [g, u, r]) assert.match(request.requestId, UUID_V4);
	assert.equal(new Set([g.requestId, u.requestId, r.requestId]).size, 3);
	assert.equal(g.storeId, "2685914682");
	assert.equal(g.sourceReference, "CT-2026-0188");
	assert.deepEqual(g.capabilities, [
		Capability.PRODUCTS_READ,
		Capability.PRODUCTS_WRITE,
	]);
	assert.equal(g.operationReason, "協助上架");
	assert.equal(g.effectiveUntil, undefined);
	assert.equal(u.operationReason, "擴大範圍");
	assert.equal(r.reason, "合約終止");
});

function timestampNow(offsetSeconds = 0) {
	const ms = Date.now() + offsetSeconds * 1000;
	return {
		$typeName: "google.protobuf.Timestamp" as const,
		seconds: BigInt(Math.floor(ms / 1000)),
		nanos: (ms % 1000) * 1_000_000,
	};
}

function entryTransport(denied: "allow" | "deny" | "forbidden") {
	return createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			preflightDelegation: () => {
				if (denied === "forbidden") {
					throw new ConnectError("no", Code.PermissionDenied);
				}
				return denied === "deny"
					? { allowed: false, denial: 9 }
					: {
							allowed: true,
							target: { storeId: "2685914682", storeName: "陳記" },
							reasonOptions: [{ reason: DelegationReason.SELLER_REQUEST }],
							capabilities: [Capability.STOREFRONT_READ],
							ttlSeconds: 600,
							idleSeconds: 900,
						};
			},
		});
	});
}

test("代行入口：不可代行的 preflight 把按鈕停用並顯示伺服器的拒絕原因（目錄文字）", async () => {
	const view = mount(
		h(MerchantOperationEntry, {
			storeId: "2685914682",
			enabled: true,
			resolveEligibility: true,
		}),
		entryTransport("deny"),
	);
	await view.render();
	const button = doc().querySelector("button.adm-operation-trigger");
	assert.ok(button);
	assert.equal((button as HTMLButtonElement).disabled, true);
	assert.equal(button.textContent, "此店家已有其他管理員正在代行");
});

test("代行入口：沒有權限時停用並顯示伺服器文字；通過時仍是可按的入口；入口關閉就整個不渲染", async () => {
	const forbidden = mount(
		h(MerchantOperationEntry, {
			storeId: "2685914682",
			enabled: true,
			resolveEligibility: true,
		}),
		entryTransport("forbidden"),
	);
	await forbidden.render();
	const blocked = doc().querySelector("button.adm-operation-trigger");
	assert.equal((blocked as HTMLButtonElement).disabled, true);
	await forbidden.unmount();

	const allowed = mount(
		h(MerchantOperationEntry, {
			storeId: "2685914682",
			enabled: true,
			resolveEligibility: true,
		}),
		entryTransport("allow"),
	);
	await allowed.render();
	const open = doc().querySelector("button.adm-operation-trigger");
	assert.equal((open as HTMLButtonElement).disabled, false);
	assert.equal(open?.getAttribute("aria-haspopup"), "dialog");
	await allowed.unmount();

	const off = mount(
		h(MerchantOperationEntry, { storeId: "1", enabled: false }),
		entryTransport("allow"),
	);
	await off.render({ settle: false });
	assert.ok(doc().querySelector("button.adm-operation-trigger") === null);
});

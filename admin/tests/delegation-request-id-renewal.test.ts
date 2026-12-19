import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	DelegationAdminService,
	PreflightDelegationResponseSchema,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	Capability,
	DelegationReason,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	authorization,
	CATALOG,
	session,
	UUID_V4,
} from "./fixtures/delegation-fixtures";
import {
	bodyText,
	byId,
	click,
	clickElement,
	dom,
	mount,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";

const h = React.createElement;
const doc = () => dom.window.document;

const OperationPreflightDialog = requireFromTest(
	"../src/features/delegated-operations/components/OperationPreflightDialog",
).default as unknown;
const DelegationAuthorizationDialog = requireFromTest(
	"../src/features/delegated-operations/components/DelegationAuthorizationDialog",
).default as unknown;
const DelegationAuthorizationRevokeDialog = requireFromTest(
	"../src/features/delegated-operations/components/DelegationAuthorizationRevokeDialog",
).default as unknown;

const HANDOFF =
	"https://web.example.com/adm/enter?code=dhof_9tJ0mQx7Kd2ZfVb3Rn8sYuC1Ea6Ph4Lw5Ti0Og2NkJ8";

const busy = () => new ConnectError("busy", Code.FailedPrecondition);
const unavailable = () => new ConnectError("down", Code.Unavailable);
const inProgress = () =>
	new ConnectError("in progress", Code.Aborted, undefined, [
		{
			desc: ErrorInfoSchema,
			value: create(ErrorInfoSchema, {
				domain: "hawkr",
				reason: "REQUEST_IN_PROGRESS",
			}),
		},
	]);
const networkError = () =>
	new ConnectError(
		"fetch failed",
		Code.Unknown,
		undefined,
		undefined,
		new TypeError("fetch failed"),
	);

const RETRYABLE = [
	["Unavailable", unavailable],
	["REQUEST_IN_PROGRESS", inProgress],
	["沒有回應的網路錯誤", networkError],
] as const;

function failFirstOnNetwork(
	inner: Transport,
	methodName: string,
	record: (requestId: string) => void,
): Transport {
	let failed = false;
	return {
		...inner,
		unary: ((method: { name: string }, ...rest: unknown[]) => {
			if (!failed && method.name === methodName) {
				failed = true;
				record((rest[3] as { requestId: string }).requestId);
				return Promise.reject(networkError());
			}
			return (inner.unary as (...a: unknown[]) => unknown)(method, ...rest);
		}) as Transport["unary"],
		stream: inner.stream,
	};
}

function at(base: number, seconds: number) {
	return timestampFromDate(new Date(base + seconds * 1000));
}

function preflight() {
	return create(PreflightDelegationResponseSchema, {
		allowed: true,
		target: {
			storeId: "2685914682",
			sellerAccountId: "2685914682",
			storeName: "陳記",
		},
		actor: { adminId: "2661027599", displayName: "alexischen" },
		reasonOptions: [
			{ reason: DelegationReason.SELLER_REQUEST, caseReferenceRequired: true },
		],
		capabilities: [Capability.STOREFRONT_READ],
		ttlSeconds: 600,
		idleSeconds: 900,
	});
}

interface StartRig {
	starts: string[];
	handoffs: string[];
	navigated: string[];
	other: string[];
	transport: Transport;
}

function startRig(
	failures: (() => ConnectError)[],
	handoffFailures = 0,
): StartRig {
	const rig: StartRig = {
		starts: [],
		handoffs: [],
		navigated: [],
		other: [],
		transport: undefined as never,
	};
	const viaNetwork = failures[0] === networkError;
	let attempt = 0;
	let handoffAttempt = 0;
	rig.transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			startDelegation: (req) => {
				const base = Date.now();
				rig.starts.push(req.requestId);
				const fail = failures[attempt++];
				if (fail && !viaNetwork) throw fail();
				return {
					session: session({
						reason: req.reason,
						caseReference: req.caseReference,
						capabilities: req.capabilities,
						issueTime: at(base, 0),
						expireTime: at(base, req.ttlSeconds ?? 600),
					}),
				};
			},
			createDelegationHandoff: (req) => {
				rig.handoffs.push(req.sessionId);
				if (handoffAttempt++ < handoffFailures) throw unavailable();
				return { handoffUrl: HANDOFF };
			},
			getSessionSummary: () => {
				rig.other.push("getSessionSummary");
				throw new ConnectError("no", Code.PermissionDenied);
			},
			listSessions: () => {
				rig.other.push("listSessions");
				throw new ConnectError("no", Code.PermissionDenied);
			},
		});
	});
	if (viaNetwork)
		rig.transport = failFirstOnNetwork(rig.transport, "StartDelegation", (id) =>
			rig.starts.push(id),
		);
	return rig;
}

async function fillAndStart(rig: StartRig) {
	const view = mount(
		h(OperationPreflightDialog, {
			preflight: preflight(),
			requestedStoreId: "2685914682",
			onClose: () => {},
			onNavigate: (url: string) => rig.navigated.push(url),
		}),
		rig.transport,
	);
	await view.render({ settle: false });
	await until(
		() =>
			doc().querySelector('input[name="reasonCode"]') !== null &&
			doc().getElementById("adm-operation-case") !== null,
		"表單載入",
	);
	await clickElement(
		doc().querySelector('input[name="reasonCode"]') as Element,
	);
	setValue(byId("adm-operation-case"), "HK-2026-0814");
	return view;
}

test("伺服器核發的 session 時間不受測試時鐘走動影響：每次讀時鐘前進 7ms 仍完成導向", async (t) => {
	const realNow = Date.now;
	let tick = 0;
	const rig = startRig([]);
	await fillAndStart(rig);
	t.mock.method(Date, "now", () => realNow() + 7 * tick++);
	await click("建立工作階段");
	await until(() => rig.navigated.length === 1, "導向");
	assert.deepEqual(rig.navigated, [HANDOFF]);
});

test("只有 create 權限（讀取摘要與列表都 PERMISSION_DENIED）也能完成 start、換交接網址、導向", async () => {
	const rig = startRig([]);
	await fillAndStart(rig);
	await click("建立工作階段");
	await until(() => rig.navigated.length === 1, "導向");
	assert.deepEqual(rig.navigated, [HANDOFF]);
	assert.equal(rig.starts.length, 1);
	assert.match(rig.starts[0], UUID_V4);
	assert.deepEqual(rig.handoffs, ["7494008076136087552"]);
	assert.deepEqual(rig.other, []);
});

test("start 遇到不可重送的錯誤（例如已有進行中的代行）：下一次送出換新的 UUIDv4", async () => {
	const rig = startRig([busy]);
	await fillAndStart(rig);
	await click("建立工作階段");
	await until(
		() => rig.starts.length === 1 && !!doc().querySelector("[role='alert']"),
		"第一次失敗",
	);
	await click("建立工作階段");
	await until(() => rig.starts.length === 2, "第二次送出");
	assert.match(rig.starts[0], UUID_V4);
	assert.match(rig.starts[1], UUID_V4);
	assert.notEqual(rig.starts[0], rig.starts[1]);
});

for (const [name, make] of RETRYABLE) {
	test(`start 遇到 ${name}：重送沿用同一個 request_id`, async () => {
		const rig = startRig([make]);
		await fillAndStart(rig);
		await click("建立工作階段");
		await until(
			() => rig.starts.length === 1 && !!doc().querySelector("[role='alert']"),
			"第一次失敗",
		);
		await click("建立工作階段");
		await until(() => rig.starts.length === 2, "第二次送出");
		assert.equal(rig.starts[0], rig.starts[1]);
	});
}

test("session 已建立但換交接網址失敗：顯示錯誤、重試只重打交接，不再 start", async () => {
	const rig = startRig([], 1);
	await fillAndStart(rig);
	await click("建立工作階段");
	await until(
		() => rig.handoffs.length === 1 && bodyText().includes("工作階段已建立"),
		"交接失敗",
	);
	assert.deepEqual(rig.navigated, []);
	await click("建立工作階段");
	await until(() => rig.navigated.length === 1, "重試後導向");
	assert.equal(rig.starts.length, 1);
	assert.equal(rig.handoffs.length, 2);
});

interface AuthRig {
	grants: string[];
	updates: string[];
	revokes: string[];
	transport: Transport;
}

function authRig(make: (() => ConnectError) | null, method: string): AuthRig {
	const rig: AuthRig = {
		grants: [],
		updates: [],
		revokes: [],
		transport: undefined as never,
	};
	const failing = (log: string[]) => {
		let first = true;
		return (id: string) => {
			log.push(id);
			if (first && make && make !== networkError) {
				first = false;
				throw make();
			}
		};
	};
	const g = failing(rig.grants);
	const u = failing(rig.updates);
	const r = failing(rig.revokes);
	rig.transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			grantAuthorization: (req) => {
				g(req.requestId);
				return { authorization: authorization(), outcome: 1 };
			},
			updateAuthorization: (req) => {
				u(req.requestId);
				return { authorization: authorization() };
			},
			revokeAuthorization: (req) => {
				r(req.requestId);
				return {
					authorization: authorization(),
					alreadyRevoked: false,
					revokedSessionIds: [],
				};
			},
		});
	});
	if (make === networkError) {
		const log =
			method === "GrantAuthorization"
				? rig.grants
				: method === "UpdateAuthorization"
					? rig.updates
					: rig.revokes;
		rig.transport = failFirstOnNetwork(rig.transport, method, (id) =>
			log.push(id),
		);
	}
	return rig;
}

async function mountGrant(rig: AuthRig, mode: "grant" | "update") {
	const view = mount(
		h(DelegationAuthorizationDialog, {
			mode,
			storeId: "2685914682",
			storeName: "梨山盛花園",
			current: mode === "update" ? authorization() : null,
			catalog: { capabilities: CATALOG },
			catalogLoading: false,
			onClose: () => {},
			onSaved: () => {},
		}),
		rig.transport,
	);
	await view.render({ settle: false });
	if (mode === "grant") {
		await clickElement(
			doc().querySelector('input[name="authorizationSource"]') as Element,
		);
		setValue(byId("adm-authorization-reference"), "CT-2026-0188");
		await clickElement(
			[...doc().querySelectorAll('input[type="checkbox"]')][1] as Element,
		);
	}
	setValue(byId("adm-authorization-reason"), "協助上架");
	return view;
}

async function mountRevoke(rig: AuthRig) {
	const view = mount(
		h(DelegationAuthorizationRevokeDialog, {
			storeId: "2685914682",
			storeName: "梨山盛花園",
			authorization: authorization(),
			activeSessionCount: 0,
			onClose: () => {},
			onRevoked: () => {},
		}),
		rig.transport,
	);
	await view.render({ settle: false });
	setValue(byId("adm-authorization-revoke-reason"), "合約終止");
	return view;
}

const FLOWS = [
	{
		name: "開通授權",
		button: "開通授權",
		log: (rig: AuthRig) => rig.grants,
		method: "GrantAuthorization",
		mountIt: (rig: AuthRig) => mountGrant(rig, "grant"),
	},
	{
		name: "調整授權",
		button: "儲存授權範圍",
		log: (rig: AuthRig) => rig.updates,
		method: "UpdateAuthorization",
		mountIt: (rig: AuthRig) => mountGrant(rig, "update"),
	},
	{
		name: "撤回授權",
		button: "撤回授權",
		log: (rig: AuthRig) => rig.revokes,
		method: "RevokeAuthorization",
		mountIt: (rig: AuthRig) => mountRevoke(rig),
	},
] as const;

async function twice(flow: (typeof FLOWS)[number], make: () => ConnectError) {
	const rig = authRig(make, flow.method);
	await flow.mountIt(rig);
	await click(flow.button);
	await until(
		() => flow.log(rig).length === 1 && !!doc().querySelector("[role='alert']"),
		"第一次失敗",
	);
	await click(flow.button);
	await until(() => flow.log(rig).length === 2, "第二次送出");
	return flow.log(rig);
}

for (const flow of FLOWS) {
	test(`${flow.name}遇到不可重送的錯誤：下一次送出換新的 UUIDv4`, async () => {
		const [first, second] = await twice(flow, busy);
		assert.match(first, UUID_V4);
		assert.match(second, UUID_V4);
		assert.notEqual(first, second);
	});
	for (const [name, make] of RETRYABLE) {
		test(`${flow.name}遇到 ${name}：重送沿用同一個 request_id`, async () => {
			const [first, second] = await twice(flow, make);
			assert.equal(first, second);
		});
	}
}

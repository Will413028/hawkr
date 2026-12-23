import assert from "node:assert/strict";
import test from "node:test";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { createRouterTransport } from "@connectrpc/connect";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { sessionRevokedByText } from "../src/features/delegated-operations/format";
import { session } from "./fixtures/delegation-fixtures";
import {
	bodyText,
	dom,
	mount,
	React,
	requireFromTest,
} from "./fixtures/dom-harness";

const h = React.createElement;
const SessionAuditConsole = requireFromTest(
	"../src/features/delegated-operations/components/SessionAuditConsole",
).default as unknown;

const SESSION_ID = "0196a2b0-0000-7000-8000-000000000001";
const REVOKED_AT = timestampFromDate(new Date("2026-08-14T12:39:29Z"));
const REVOKE_REASON = "賣家來電表示已自行處理，提前中止本次代行。";

function transportOf(
	current: ReturnType<typeof session>,
	auditLogs: {
		id: string;
		changedFields: {
			field: string;
			label: string;
			before?: string;
			after?: string;
		}[];
	}[] = [],
) {
	return createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			getSessionSummary: () => ({
				summary: {
					session: current,
					durationSeconds: 327,
					operationCount: 2,
					auditRetentionDays: 730,
				},
			}),
			listAuditLogs: () => ({
				auditLogs,
				nextPageToken: "",
				totalSize: auditLogs.length,
			}),
		});
	});
}

test("撤銷者那一行：全形括號結尾不再補半形空格", () => {
	const line = sessionRevokedByText(
		REVOKED_AT,
		"ops-admin@example.com",
		"2661027599",
	);
	assert.match(line, /由 ops-admin@example\.com（2661027599）撤銷$/u);
	assert.doesNotMatch(line, /）\s撤銷/u);
});

test("撤銷者缺席時說得出缺了什麼，不是省略整句", () => {
	assert.match(
		sessionRevokedByText(REVOKED_AT, undefined, "2661027599"),
		/由 管理員（2661027599）撤銷$/u,
	);
	assert.match(
		sessionRevokedByText(REVOKED_AT, "ops-admin@example.com", undefined),
		/由 ops-admin@example\.com 撤銷$/u,
	);
	assert.match(
		sessionRevokedByText(REVOKED_AT, undefined, undefined),
		/由 未記錄操作者撤銷$/u,
	);
});

test("已撤銷的工作階段：畫面上讀得到誰撤的、什麼時候、為什麼", async () => {
	const view = mount(
		h(SessionAuditConsole, { sessionId: SESSION_ID }),
		transportOf(
			session({
				status: DelegationStatus.REVOKED,
				endTime: REVOKED_AT,
				revokeTime: REVOKED_AT,
				revokedByAdminId: "2661027599",
				revokedByDisplayName: "ops-admin@example.com",
				revokeReason: REVOKE_REASON,
			}),
		),
	);
	await view.render();
	const text = bodyText();
	assert.ok(text.includes(REVOKE_REASON));
	assert.ok(text.includes("ops-admin@example.com"));
	assert.ok(text.includes("2661027599"));
	assert.ok(text.includes("2026/08/14 20:39:29"));
	assert.ok(text.includes("撤銷紀錄"));
	assert.ok(dom.window.document.querySelector(".adm-audit-revocation"));
});

test("未撤銷的工作階段不得多出一塊空白區", async () => {
	const view = mount(
		h(SessionAuditConsole, { sessionId: SESSION_ID }),
		transportOf(session()),
	);
	await view.render();
	const text = bodyText();
	assert.ok(text.includes("工作階段摘要"));
	assert.ok(text.includes("OPS-1KXP05J5SRQPS"));
	assert.equal(
		dom.window.document.querySelector(".adm-audit-revocation"),
		null,
	);
	assert.doesNotMatch(text, /撤銷紀錄|未記錄撤銷理由|未記錄操作者/u);
});

test("已撤銷但伺服器沒有撤銷時間時整塊不渲染，不得宣稱「未記錄」", async () => {
	const view = mount(
		h(SessionAuditConsole, { sessionId: SESSION_ID }),
		transportOf(session({ status: DelegationStatus.REVOKED })),
	);
	await view.render();
	const text = bodyText();
	assert.ok(text.includes("工作階段摘要"));
	assert.ok(text.includes("已撤銷"));
	assert.equal(
		dom.window.document.querySelector(".adm-audit-revocation"),
		null,
	);
	assert.doesNotMatch(text, /未記錄撤銷理由/u);
});

test("變更摘要：只記欄位名的只列名稱，有前後值的列出前後值", async () => {
	const view = mount(
		h(SessionAuditConsole, { sessionId: SESSION_ID }),
		transportOf(session(), [
			{
				id: "0196a2b0-0000-7000-8000-000000000002",
				changedFields: [
					{ field: "store_name", label: "店家名稱" },
					{ field: "logo", label: "商店 Logo" },
					{ field: "stock", label: "庫存", before: "3", after: "5" },
				],
			},
		]),
	);
	await view.render();
	assert.ok(bodyText().includes("店家名稱；商店 Logo；庫存 3 → 5"));
});

test("超過保留期的工作階段：一行說明取代動作數與稽核清單，不顯示 0", async () => {
	const transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			getSessionSummary: () => ({
				summary: {
					session: session(),
					durationSeconds: 327,
					auditRetentionDays: 730,
					recordsExpired: true,
				},
			}),
			listAuditLogs: () => ({ auditLogs: [], nextPageToken: "", totalSize: 0 }),
		});
	});
	const view = mount(
		h(SessionAuditConsole, { sessionId: SESSION_ID }),
		transport,
	);
	await view.render();
	const text = bodyText();
	assert.ok(text.includes("操作紀錄已超過 730 天的保留期限"));
	assert.doesNotMatch(text, /成功操作|風險操作|操作結果|還沒有任何代行操作/u);
	assert.equal(dom.window.document.querySelector(".adm-audit-table"), null);
});

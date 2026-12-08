import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { delegatedAuditUrl } from "../features/delegated-operations/state/session";

const ADM = "https://adm.example.com";

test("有 sessionId 時指向該工作階段的稽核主控台", () => {
	assert.equal(
		delegatedAuditUrl(ADM, "7494024509996597248"),
		`${ADM}/admin/delegated-operations/7494024509996597248`,
	);
});

test("summary 未到手時退到查詢頁，而不是組出 /undefined 或 /null", () => {
	for (const value of [null, undefined, ""]) {
		assert.equal(
			delegatedAuditUrl(ADM, value),
			`${ADM}/admin/delegated-operations`,
		);
	}
});

test("sessionId 一律編碼，不得直接串進路徑", () => {
	assert.equal(
		delegatedAuditUrl(ADM, "a/b?c#d"),
		`${ADM}/admin/delegated-operations/a%2Fb%3Fc%23d`,
	);
});

test("AdmRail 用 auditUrl，不得再組任何 fragment 連結", () => {
	const source = readFileSync(
		"features/delegated-operations/components/AdmRail.tsx",
		"utf8",
	);
	assert.match(source, /href=\{auditUrl\}/u);
	assert.doesNotMatch(
		source,
		/delegated-operation-audit/u,
		"錨點在 admin repo 不存在，連回去就是一條死路",
	);
	assert.doesNotMatch(
		source,
		/href=\{`\$\{returnUrl\}#/u,
		"returnUrl 是商家詳情頁；掛 fragment 到它上面等於把人丟回商家頁",
	);
});

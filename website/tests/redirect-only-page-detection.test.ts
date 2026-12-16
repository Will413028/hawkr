import assert from "node:assert/strict";
import test from "node:test";
import {
	discoverRedirectOnlyPages,
	isRedirectOnlyPageSource,
} from "./e2e/helpers/app-route-inventory";

test("守衛行不會讓一個 redirect-only 頁換類別", () => {
	const guarded = `
import { notFound } from "next/navigation";

export default async function Page() {
	if (!ENABLED) notFound();
	redirect({
		href: "/target",
		locale: "zh-TW",
	});
}
`;
	assert.equal(isRedirectOnlyPageSource(guarded), true);

	const unguarded = `
export default function Page() {
	redirect("/target");
}
`;
	assert.equal(isRedirectOnlyPageSource(unguarded), true);

	const renders = `
export default function Page() {
	if (!ENABLED) notFound();
	redirect("/target");
	return <div />;
}
`;
	assert.equal(isRedirectOnlyPageSource(renders), false);

	const routes = discoverRedirectOnlyPages();
	assert.ok(routes.includes("/seller-center"));
});

test("會渲染的頁面不算 redirect-only", () => {
	const routes = discoverRedirectOnlyPages();
	assert.ok(!routes.includes("/about"));
	assert.ok(!routes.includes("/"));
	assert.ok(
		routes.length <= 5,
		`redirect-only 頁暴增到 ${routes.length} 條，偵測器多半放太寬：${JSON.stringify(routes)}`,
	);
});

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { PostPublishStatusBadge } from "../features/seller-center/posts/PostDraftBadge";
import { IntlTestWrapper } from "./mocks/intl-test-wrapper";

const renderBadge = (
	props: React.ComponentProps<typeof PostPublishStatusBadge>,
) =>
	renderToStaticMarkup(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(PostPublishStatusBadge, props),
		),
	);

const render = (publishStatus?: PostStatus) => renderBadge({ publishStatus });

test("已下架狀態畫出「已下架」pill", () => {
	const html = render(PostStatus.UNPUBLISHED);
	assert.ok(html.includes("已下架"), html);
	assert.ok(!html.includes("平台下架"), "已下架不是平台強制下架");
	assert.ok(!html.includes("草稿"), "已下架不是草稿");
});

test("草稿狀態畫出「草稿」pill", () => {
	const html = render(PostStatus.DRAFT);
	assert.ok(html.includes("草稿"), html);
	assert.ok(!html.includes("已下架"), "草稿不是已下架");
});

test("列表與詳情彈窗都走單一分派點", () => {
	for (const path of [
		"../features/seller-center/posts/SellerPostsClient.tsx",
		"../features/seller-center/posts/SellerPostDetailModal.tsx",
	]) {
		const source = readFileSync(new URL(path, import.meta.url), "utf8");
		assert.ok(
			source.includes("<PostPublishStatusBadge"),
			`${path} 沒有渲染 PostPublishStatusBadge`,
		);
		assert.ok(
			!/\bisPostDraft\s*\(/.test(source),
			`${path} 仍自行判斷未發布 ⇒ 已下架會再次落在判斷之間`,
		);
	}
});

test("已發布只有列表要求時才畫，缺值一律不畫（含不留空外框）", () => {
	assert.equal(render(PostStatus.PUBLISHED), "");
	assert.equal(render(undefined), "");
	assert.equal(render(PostStatus.UNSPECIFIED), "");
	assert.ok(
		renderBadge({
			publishStatus: PostStatus.PUBLISHED,
			showPublished: true,
		}).includes("已發布"),
	);
});

const renderScheduled = (
	publishStatus: PostStatus,
	scheduledPublishAt?: string,
) => renderBadge({ publishStatus, scheduledPublishAt });

test("草稿與已下架有排程：畫「已排程」與台北時間，不畫原狀態", () => {
	for (const status of [PostStatus.DRAFT, PostStatus.UNPUBLISHED]) {
		const html = renderScheduled(status, "2026-10-20T01:05:00Z");
		assert.ok(html.includes("已排程"), html);
		assert.ok(html.includes("10/20 09:05 發布"), html);
		assert.ok(!html.includes("草稿") && !html.includes("已下架"), html);
	}
});

test("沒有排程就不畫排程", () => {
	assert.ok(!renderScheduled(PostStatus.DRAFT).includes("已排程"));
});

test("已發布即使帶了排程欄位也不畫排程", () => {
	assert.ok(
		!renderScheduled(PostStatus.PUBLISHED, "2026-10-20T01:05:00Z").includes(
			"已排程",
		),
	);
});

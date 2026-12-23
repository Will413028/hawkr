import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import PostPublishControl from "../features/seller-center/posts/PostPublishControl";
import { postPublishToggleTarget } from "../features/seller-center/posts/postPublishActions";
import { PostPublishStatus } from "../lib/codemeta/enums";
import { IntlTestWrapper } from "./mocks/intl-test-wrapper";

const PUBLISH_LABEL = "發布";
const REPUBLISH_LABEL = "重新上架";
const UNPUBLISH_LABEL = "下架";

function render(
	props: Partial<React.ComponentProps<typeof PostPublishControl>> = {},
): string {
	return renderToStaticMarkup(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(PostPublishControl, {
				hasImage: true,
				onToggle: () => {},
				...props,
			}),
		),
	);
}

type ClickableProps = {
	children?: React.ReactNode;
	onClick?: (event: unknown) => void;
};

function firstClickHandler(
	node: React.ReactNode,
): ClickableProps["onClick"] | undefined {
	if (Array.isArray(node)) {
		for (const child of node) {
			const handler = firstClickHandler(child);
			if (handler) return handler;
		}
		return undefined;
	}
	if (!React.isValidElement<ClickableProps>(node)) return undefined;
	if (typeof node.props.onClick === "function") return node.props.onClick;
	return firstClickHandler(node.props.children);
}

function activate(
	props: React.ComponentProps<typeof PostPublishControl>,
): void {
	let control: React.ReactNode = null;
	renderToStaticMarkup(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(() => {
				control = PostPublishControl(props);
				return null;
			}),
		),
	);
	const onClick = firstClickHandler(control);
	assert.ok(onClick, "發布控制項必須保留可觸發提示的 click handler");
	onClick({
		preventDefault() {},
		stopPropagation() {},
	});
}

function hasVisibleLabel(html: string, label: string): boolean {
	return html.includes(`>${label}</span>`);
}

function actionButton(
	html: string,
): { ariaLabel: string; title: string; disabled: boolean } | null {
	const tag = html.match(/<button\b[^>]*>/)?.[0];
	if (!tag) return null;
	return {
		ariaLabel: /aria-label="([^"]*)"/.exec(tag)?.[1] ?? "",
		title: /title="([^"]*)"/.exec(tag)?.[1] ?? "",
		disabled: /\sdisabled=""/.test(tag),
	};
}

test("兩個動詞不同（否則下面每一條互斥斷言都恆真，等於沒驗）", () => {
	assert.ok(PUBLISH_LABEL, "發布動詞取不到");
	assert.ok(UNPUBLISH_LABEL, "下架動詞取不到");
	assert.notEqual(PUBLISH_LABEL, UNPUBLISH_LABEL);
});

test("① 未發布的貼文有「發布」入口", () => {
	const html = render({ publishStatus: PostPublishStatus.DRAFT });
	assert.ok(
		hasVisibleLabel(html, PUBLISH_LABEL),
		`4401 應給「${PUBLISH_LABEL}」按鈕，實得：${html}`,
	);
	assert.ok(!hasVisibleLabel(html, UNPUBLISH_LABEL), "4401 不該出現下架");
	assert.equal(actionButton(html)?.ariaLabel, PUBLISH_LABEL);
	assert.equal(
		actionButton(html)?.disabled,
		false,
		"未停權、未被平台下架時發布鍵應可按",
	);
});

test("② 已發布的貼文有「下架」入口", () => {
	const html = render({ publishStatus: PostPublishStatus.PUBLISHED });
	assert.ok(
		hasVisibleLabel(html, UNPUBLISH_LABEL),
		`4402 應給「${UNPUBLISH_LABEL}」按鈕，實得：${html}`,
	);
	assert.ok(!hasVisibleLabel(html, PUBLISH_LABEL), "4402 不該出現發布");
	assert.equal(actionButton(html)?.ariaLabel, UNPUBLISH_LABEL);
	assert.equal(
		actionButton(html)?.disabled,
		false,
		"下架是收縮型，任何情況都不該被停用",
	);
});

test("已下架的貼文可以再次發布", () => {
	const html = render({ publishStatus: PostPublishStatus.UNPUBLISHED });
	assert.ok(
		hasVisibleLabel(html, REPUBLISH_LABEL),
		`4403 應給「${REPUBLISH_LABEL}」`,
	);
	assert.equal(actionButton(html)?.disabled, false);
});

test("無圖的未發布／已下架貼文：發布呈現照片閘門，觸發只提示而不送出", () => {
	for (const publishStatus of [
		PostPublishStatus.DRAFT,
		PostPublishStatus.UNPUBLISHED,
	]) {
		let toggled: string | null = null;
		const props: React.ComponentProps<typeof PostPublishControl> = {
			publishStatus,
			hasImage: false,
			onToggle: (target) => {
				toggled = target;
			},
		};
		const html = render(props);

		assert.ok(
			hasVisibleLabel(
				html,
				publishStatus === PostPublishStatus.UNPUBLISHED
					? REPUBLISH_LABEL
					: PUBLISH_LABEL,
			),
		);
		assert.match(
			html,
			/data-image-required="true"/,
			`${publishStatus} 無圖時必須帶可辨識的照片閘門狀態`,
		);
		assert.match(html, /請先補上照片/, "畫面必須說明如何解除閘門");
		assert.match(
			actionButton(html)?.ariaLabel ?? "",
			/請先補上照片/,
			"不能只靠滑鼠 tooltip；輔助科技也要讀得到缺圖原因",
		);
		assert.equal(
			actionButton(html)?.disabled,
			false,
			"照片閘門不可用 native disabled，否則使用者無法觸發補圖提示",
		);

		activate(props);
		assert.equal(toggled, null, "無圖提示不得漏呼叫發布 onToggle");
	}
});

test("有圖時發布照常送出，且不殘留照片閘門", () => {
	let toggled: string | null = null;
	const props: React.ComponentProps<typeof PostPublishControl> = {
		publishStatus: PostPublishStatus.DRAFT,
		hasImage: true,
		onToggle: (target) => {
			toggled = target;
		},
	};
	const html = render(props);

	assert.doesNotMatch(html, /data-image-required="true"/);
	assert.doesNotMatch(actionButton(html)?.ariaLabel ?? "", /請先補上照片/);
	assert.equal(actionButton(html)?.disabled, false);
	activate(props);
	assert.equal(toggled, PostPublishStatus.PUBLISHED);
});

test("無圖只擋擴張方向：已發布貼文仍可下架", () => {
	let toggled: string | null = null;
	const props: React.ComponentProps<typeof PostPublishControl> = {
		publishStatus: PostPublishStatus.PUBLISHED,
		hasImage: false,
		onToggle: (target) => {
			toggled = target;
		},
	};
	const html = render(props);

	assert.ok(hasVisibleLabel(html, UNPUBLISH_LABEL));
	assert.doesNotMatch(html, /data-image-required="true"/);
	assert.doesNotMatch(actionButton(html)?.ariaLabel ?? "", /請先補上照片/);
	assert.equal(actionButton(html)?.disabled, false);
	activate(props);
	assert.equal(toggled, PostPublishStatus.UNPUBLISHED);
});

test("③ 停權賣家看不到發布入口", () => {
	for (const status of [
		PostPublishStatus.DRAFT,
		PostPublishStatus.UNPUBLISHED,
	]) {
		const html = render({ publishStatus: status, suspended: true });
		assert.equal(html, "", `停權賣家在 ${status} 仍看得到發布入口：${html}`);
	}
});

test("③ 停權賣家仍看得到下架入口（收縮型自清不可被拿走）", () => {
	const html = render({
		publishStatus: PostPublishStatus.PUBLISHED,
		suspended: true,
	});
	assert.ok(
		hasVisibleLabel(html, UNPUBLISH_LABEL),
		`停權賣家應仍能下架自己的貼文，實得：${html}`,
	);
	assert.equal(actionButton(html)?.disabled, false, "停權時下架鍵不得被停用");
});

test("④ 任何狀態組合都不提供「改回未發布」的選項", () => {
	const draftLabel = "草稿";
	for (const publishStatus of [
		PostPublishStatus.DRAFT,
		PostPublishStatus.PUBLISHED,
		PostPublishStatus.UNPUBLISHED,
		undefined,
		"",
		"9999",
	]) {
		for (const suspended of [false, true]) {
			for (const hidden of [false, true]) {
				const html = render({ publishStatus, suspended, hidden });
				assert.ok(
					!html.includes(draftLabel),
					`(${publishStatus}/${suspended}/${hidden}) 畫出了「${draftLabel}」入口：${html}`,
				);
				assert.notEqual(
					postPublishToggleTarget(publishStatus),
					PostPublishStatus.DRAFT,
				);
			}
		}
	}
});

test("缺值不畫任何東西（上游沒給 ≠ 已發布）", () => {
	assert.equal(render({ publishStatus: undefined }), "");
	assert.equal(render({ publishStatus: "" }), "");
});

test("平台下架的貼文：發布鍵停用並說明，下架鍵照常", () => {
	const blocked = render({
		publishStatus: PostPublishStatus.DRAFT,
		hidden: true,
	});
	assert.ok(hasVisibleLabel(blocked, PUBLISH_LABEL), "應仍畫出發布鍵");
	assert.equal(actionButton(blocked)?.disabled, true, "平台下架時發布鍵應停用");
	assert.ok(
		actionButton(blocked)?.title.includes("買家仍看不到"),
		`停用要說得出理由，實得：${actionButton(blocked)?.title}`,
	);

	const shrink = render({
		publishStatus: PostPublishStatus.PUBLISHED,
		hidden: true,
	});
	assert.ok(hasVisibleLabel(shrink, UNPUBLISH_LABEL));
	assert.equal(
		actionButton(shrink)?.disabled,
		false,
		"只擋擴張方向，下架一律允許",
	);
});

test("賣家貼文列表的桌機／手機入口都傳入停權、平台下架與權威圖片狀態", () => {
	const source = readFileSync(
		new URL(
			"../features/seller-center/posts/SellerPostsClient.tsx",
			import.meta.url,
		),
		"utf8",
	);
	assert.ok(
		source.includes("<PostPublishControl"),
		"SellerPostsClient 沒有渲染 PostPublishControl ⇒ 端點依舊零 caller",
	);
	assert.ok(
		/suspended=\{writeLocked\}/.test(source),
		"沒把停權旗標傳進去 ⇒ 停權賣家會看到一顆按下去必定 9240 的發布鍵",
	);
	assert.ok(
		/hidden=\{isPostHidden\(post\)\}/.test(source),
		"沒把平台下架旗標傳進去 ⇒ 會宣稱一則被平台下架的貼文發布後買家看得到",
	);
	assert.ok(
		/hasImage=\{Boolean\(post\.imageKeys\[0\]\)\}/.test(source),
		"沒用該列的 imageKeys[0] 判斷就能無圖發布",
	);
	assert.ok(
		/\{rowActions\(p\)\}/.test(source) && /\{rowActions\(post\)\}/.test(source),
		"桌機與手機要共用同一組列上按鈕",
	);
});

test("資料層有 publish / unpublish 兩條路徑", () => {
	const source = readFileSync(
		new URL("../lib/posts/owner.ts", import.meta.url),
		"utf8",
	);
	assert.ok(
		/client\.publishPost\(/.test(source) &&
			/client\.unpublishPost\(/.test(source),
		"owner 資料層沒有呼叫 PublishPost／UnpublishPost",
	);
	assert.ok(
		/if \(published\) await client\.publishPost[\s\S]*else await client\.unpublishPost/.test(
			source,
		),
		"owner 資料層沒有依目標狀態選 Publish／Unpublish",
	);
});

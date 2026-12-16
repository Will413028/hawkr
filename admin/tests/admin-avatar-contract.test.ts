import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { buildImageUrl } from "../src/utils/media";

const MEDIA_BASE = "https://test-media.example.com";
const originalGate = process.env.NEXT_PUBLIC_MEDIA_BASE_URL;

afterEach(() => {
	if (originalGate) process.env.NEXT_PUBLIC_MEDIA_BASE_URL = originalGate;
	else delete process.env.NEXT_PUBLIC_MEDIA_BASE_URL;
});

const APPEAL_LIST_BODY = {
	data: {
		records: [
			{
				caseNo: "A674611149",
				orderNo: "O869122935",
				buyerId: "7489877415879899167",
				storeId: "7487768729113814280",
				appealState: "10",
				appealSubmittedAt: "2026-08-04T08:04:50.200162Z",
				lastRejectedAt: "2026-08-04T08:04:30.30531Z",
				refundableAmount: "225",
				buyerName: "測試買家",
				avatarKey: "public/defaults/buyer_avatar.png",
				avatarUrl:
					"https://test-media.example.com/i/original/public/defaults/buyer_avatar.png",
				sellerName: "測試",
				logoKey: "public/defaults/seller_logo.png",
				logoUrl:
					"https://test-media.example.com/i/original/public/defaults/seller_logo.png",
			},
			{
				caseNo: "A884827652",
				orderNo: "O465780801",
				buyerId: "7489760880179860732",
				storeId: "7487768729113814280",
				appealState: "30",
				appealSubmittedAt: "2026-08-03T02:57:54.505698Z",
				lastRejectedAt: "2026-08-03T02:57:54.334447Z",
				refundableAmount: "225",
				buyerName: "測試買家",
				avatarKey: "public/defaults/buyer_avatar.png",
				avatarUrl:
					"https://test-media.example.com/i/original/public/defaults/buyer_avatar.png",
				sellerName: "測試",
				logoKey: "public/defaults/seller_logo.png",
				logoUrl:
					"https://test-media.example.com/i/original/public/defaults/seller_logo.png",
			},
		],
		total: "31",
		page: "1",
		pageSize: "3",
	},
	message: "success",
	code: 0,
} as const;

const ADMIN_ORDERS_BODY = {
	data: {
		records: [
			{
				buyerNickname: "WEI-HAO WU",
				status: "10",
				totalActualAmount: "427",
				itemCount: "1",
				storeId: "7489859548420286732",
				sellerName: "測試",
				logoKey: "public/defaults/seller_logo.png",
				logoUrl:
					"https://test-media.example.com/i/original/public/defaults/seller_logo.png",
				shippingMethod: "3001",
				deliveryTemp: "3201",
				buyerId: "7490573739669774333",
				statusSummary: "已完成付款，等待商家備貨出貨。",
				createTime: "2026-08-05T01:09:34.946039Z",
				avatarKey: "public/defaults/buyer_avatar.png",
				avatarUrl:
					"https://test-media.example.com/i/original/public/defaults/buyer_avatar.png",
				orderNo: "O312601501",
			},
			{
				buyerNickname: "flow-verify-test",
				status: "50",
				totalActualAmount: "225",
				itemCount: "1",
				storeId: "7487768729113814280",
				sellerName: "測試",
				logoKey: "public/defaults/seller_logo.png",
				logoUrl:
					"https://test-media.example.com/i/original/public/defaults/seller_logo.png",
				shippingMethod: "3001",
				deliveryTemp: "3201",
				buyerId: "7489534863566774901",
				statusSummary: "訂單已完成，感謝您的購買！",
				createTime: "2026-08-04T22:48:45.267637Z",
				avatarKey: "public/defaults/buyer_avatar.png",
				avatarUrl:
					"https://test-media.example.com/i/original/public/defaults/buyer_avatar.png",
				orderNo: "O832117102",
			},
		],
		total: "204",
	},
	message: "success",
	code: 0,
} as const;

const BANNED_AVATAR_KEYS = [
	"buyerAvatarKey",
	"buyerAvatarUrl",
	"userAvatarKey",
	"userAvatarUrl",
	"targetAvatarKey",
	"targetAvatarUrl",
	"senderAvatar",
	"userAvatar",
	"avatar",
] as const;

function assertFlatAvatarPair(
	row: Record<string, unknown>,
	label: string,
): void {
	assert.ok("avatarKey" in row, `${label} 缺 avatarKey（SSOT objectKey）`);
	assert.ok("avatarUrl" in row, `${label} 缺 avatarUrl`);
	for (const banned of BANNED_AVATAR_KEYS) {
		assert.equal(
			banned in row,
			false,
			`${label} 出現舊欄位 ${banned} —— 收斂被回退了`,
		);
	}
}

test("爭議列表每筆的買家頭像是扁平成對 avatarKey/avatarUrl", () => {
	const records = APPEAL_LIST_BODY.data.records;
	assert.ok(records.length > 0, "fixture 為空的話下面整段都不會執行");
	for (const r of records) {
		assertFlatAvatarPair(r, `appeal ${r.caseNo}`);
		assert.ok(r.avatarKey.length > 0);
		assert.ok(r.avatarUrl.includes(`/i/original/${r.avatarKey}`));
		assert.notEqual(r.avatarKey, r.logoKey);
	}
});

test("商家詳情的訂單列表每筆的買家頭像是扁平成對 avatarKey/avatarUrl", () => {
	const records = ADMIN_ORDERS_BODY.data.records;
	assert.ok(records.length > 0);
	for (const o of records) {
		assertFlatAvatarPair(o, `order ${o.orderNo}`);
		assert.ok(o.avatarKey.length > 0);
		assert.notEqual(o.avatarKey, o.logoKey);
	}
});

test("merchants 頁的取值運算：avatarKey 過 buildImageUrl 拿到 avatar preset URL", () => {
	process.env.NEXT_PUBLIC_MEDIA_BASE_URL = MEDIA_BASE;
	const o = ADMIN_ORDERS_BODY.data.records[0];
	assert.equal(
		buildImageUrl(o.avatarKey, "avatar"),
		`${MEDIA_BASE}/i/avatar/${o.avatarKey}`,
	);
	assert.equal(
		buildImageUrl(o.avatarUrl, "avatar"),
		`${MEDIA_BASE}/i/avatar/${o.avatarKey}`,
	);
	assert.ok(o.avatarUrl.startsWith(`${MEDIA_BASE}/i/original/`));
});

test("讀錯 key 拿到的是 undefined，buildImageUrl 回空字串而非破圖 src", () => {
	process.env.NEXT_PUBLIC_MEDIA_BASE_URL = MEDIA_BASE;
	const o = ADMIN_ORDERS_BODY.data.records[0] as Record<string, string>;
	assert.equal(o.buyerAvatarUrl, undefined);
	assert.equal(buildImageUrl(o.buyerAvatarUrl, "avatar"), "");
});

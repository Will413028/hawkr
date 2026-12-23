import assert from "node:assert/strict";
import { test } from "node:test";
import { normalizeOrder } from "../lib/orders/repo";

test("normalizeOrder keeps receiver name separate from buyer/customer names", () => {
	const orders = [
		{
			orderNo: "O-recipient",
			status: "10",
			createdAt: "2026-06-25T12:00:00Z",
			totalActualAmount: "999",
			buyerName: "卡秋山林",
			shipping: {
				recipientName: "林小明",
				receiverPhone: "0900123123",
				store_name: "台北測試門市",
			},
		},
		{
			orderNo: "O-recipient-only",
			status: "10",
			createdAt: "2026-06-25T12:00:00Z",
			totalActualAmount: "999",
			receiverName: "只應顯示於詳情",
			receiverPhone: "0900123123",
		},
		{
			orderNo: "O-buyer-only",
			status: "10",
			createdAt: "2026-06-25T12:00:00Z",
			totalActualAmount: "999",
			buyerName: "卡秋山林",
			customerName: "會員名稱",
			shipping: {
				buyerName: "卡秋山林",
				customerName: "會員名稱",
				receiverPhone: "0900123123",
			},
		},
	].map(normalizeOrder);

	assert.equal(orders[0].buyerName, "卡秋山林");
	assert.equal(orders[0].shipping?.receiverName, "林小明");
	assert.equal(Object.hasOwn(orders[0].shipping ?? {}, "storeName"), false);
	assert.equal(orders[1].buyerName, undefined);
	assert.equal(orders[1].shipping?.receiverName, "只應顯示於詳情");
	assert.equal(orders[2].buyerName, "卡秋山林");
	assert.equal(orders[2].shipping?.receiverName, undefined);
});

test("normalizeOrder reads the buyer avatar from the objectKey SSOT, not the URL twin", () => {
	const orders = [
		{
			orderNo: "O-buyer-profile",
			status: "10",
			nickname: "Hawkr 買家",
			avatarKey: "public/buyer_avatar/2623900520/a.png",
			avatarUrl:
				"https://test-media.example.com/i/original/public/buyer_avatar/2623900520/a.png",
		},
	].map(normalizeOrder);

	assert.equal(orders[0].buyerName, "Hawkr 買家");
	assert.equal(orders[0].buyerAvatar, "public/buyer_avatar/2623900520/a.png");
});

test("normalizeOrder does not infer shipping from the seller store identity", () => {
	const orders = [
		{
			orderNo: "O-store-only",
			status: "10",
			createdAt: "2026-06-25T12:00:00Z",
			totalActualAmount: "999",
			storeId: "123",
			storeName: "賣家店名",
		},
		{
			orderNo: "O-receiver",
			status: "10",
			createdAt: "2026-06-25T12:00:00Z",
			totalActualAmount: "999",
			storeId: "123",
			receiverName: "林小明",
		},
	].map(normalizeOrder);

	assert.equal(orders[0].shipping, undefined);
	assert.equal(orders[1].shipping?.receiverName, "林小明");
});

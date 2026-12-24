import assert from "node:assert/strict";
import test from "node:test";
import { Code, ConnectError } from "@connectrpc/connect";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";
import { actionErrorText, runAction } from "../src/lib/connect-action";
import {
	AdminError,
	adminErrorText,
	connectErrorText,
	ShownError,
} from "../src/lib/error-text";

const wrapped = () => ConnectError.from(new TypeError("Failed to fetch"));

test("connectErrorText：網路層失敗用呼叫端的句子（不是「系統錯誤」），Connect 錯誤照預設文字", () => {
	assert.equal(connectErrorText(wrapped(), "通報讀取失敗"), "通報讀取失敗");
	assert.equal(
		connectErrorText(new TypeError("x"), "通報讀取失敗"),
		"通報讀取失敗",
	);
	assert.equal(
		connectErrorText(
			new ConnectError("down", Code.Unavailable),
			"通報讀取失敗",
		),
		defaultErrorTextZhTW(Code.Unavailable),
	);
});

test("connectErrorText：本地錯誤只顯示呈現層的句子，不認得的 message 不外露", () => {
	assert.equal(
		connectErrorText(new Error("developer only"), "讀取失敗"),
		"讀取失敗",
	);
	assert.equal(
		connectErrorText(new AdminError("image.processFailed"), "讀取失敗"),
		adminErrorText("image.processFailed"),
	);
	assert.equal(
		connectErrorText(new ShownError("組好的句子"), "讀取失敗"),
		"組好的句子",
	);
	assert.ok(
		adminErrorText("account.tooManyPages", {
			email: "a@b.co",
			pages: 5,
		}).includes("a@b.co"),
	);
});

test("actionErrorText 與 runAction：網路層失敗回呼叫端的句子，不當成版本衝突、不重讀", async () => {
	assert.equal(actionErrorText(wrapped(), "分案失敗", "衝突"), "分案失敗");
	let reloads = 0;
	const result = await runAction(() => Promise.reject(wrapped()), {
		reload: async () => {
			reloads++;
		},
		fallback: "分案失敗，通報沒有變動；請確認網路狀態後再試一次。",
		conflictText: "衝突",
	});
	assert.deepEqual(result, {
		ok: false,
		kind: "message",
		text: "分案失敗，通報沒有變動；請確認網路狀態後再試一次。",
		noResponse: true,
	});
	assert.equal(reloads, 0);
});

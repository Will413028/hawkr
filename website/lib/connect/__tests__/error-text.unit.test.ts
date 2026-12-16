import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { describe, expect, it } from "vitest";
import { actionErrorText } from "../error-text";

const defaults = (code: Code) => `default-${Code[code]}`;

describe("actionErrorText", () => {
	it("Connect 錯誤顯示伺服器的在地化訊息，不帶代碼前綴", () => {
		const err = new ConnectError(
			"這則貼文正在審核中，審核完成前暫時無法發布或排程",
			Code.FailedPrecondition,
		);
		err.details.push({
			desc: LocalizedMessageSchema,
			value: create(LocalizedMessageSchema, {
				locale: "zh-TW",
				message: "這則貼文正在審核中，審核完成前暫時無法發布或排程",
			}),
		});
		expect(actionErrorText(err, defaults)).toBe(
			"這則貼文正在審核中，審核完成前暫時無法發布或排程",
		);
	});

	it("Connect 錯誤沒有在地化訊息時用代碼的預設文字", () => {
		const err = new ConnectError("raw", Code.FailedPrecondition);
		expect(actionErrorText(err, defaults)).toBe("default-FailedPrecondition");
	});

	it("非 Connect 錯誤沿用原本的訊息，沒有訊息時用預設文字", () => {
		expect(actionErrorText(new Error("rest"), defaults)).toBe("rest");
		expect(actionErrorText("x", defaults)).toBe("default-Unknown");
		expect(actionErrorText(new Error(""), defaults)).toBe("default-Unknown");
	});
});

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { describe, expect, it } from "vitest";
import { UserFacingError } from "../../errors/user-facing-error";
import { defaultErrorTextFor } from "../../i18n/ui-text";
import { actionErrorText, optionalErrorText } from "../error-text";

const defaults = (code: Code) => `default-${Code[code]}`;

function localized(code: Code, message: string): ConnectError {
	const err = new ConnectError("developer only detail", code);
	err.details.push({
		desc: LocalizedMessageSchema,
		value: create(LocalizedMessageSchema, { locale: "zh-TW", message }),
	});
	return err;
}

describe.each(["zh-TW", "en"] as const)("actionErrorText in %s", (locale) => {
	const catalog = defaultErrorTextFor(locale);

	it("shows the server's localized sentence without a code prefix", () => {
		const sentence = "這則貼文正在審核中";
		expect(
			actionErrorText(
				localized(Code.FailedPrecondition, sentence),
				defaultErrorTextFor(locale),
			),
		).toBe(sentence);
	});

	it("shows the catalog sentence, never the developer message", () => {
		const text = actionErrorText(
			new ConnectError("developer only detail", Code.InvalidArgument),
			catalog,
		);
		expect(text).toBe(catalog(Code.InvalidArgument));
		expect(text).not.toContain("[invalid_argument]");
		expect(text).not.toContain("developer only detail");
	});

	it("hides the message of an unknown error", () => {
		const text = actionErrorText(new TypeError("Failed to fetch"), catalog);
		expect(text).toBe(catalog(Code.Unknown));
		expect(text).not.toContain("Failed to fetch");
	});
});

describe("actionErrorText", () => {
	it("keeps a sentence the website threw for the user", () => {
		expect(actionErrorText(new UserFacingError("圖片載入失敗"), defaults)).toBe(
			"圖片載入失敗",
		);
		expect(actionErrorText(new UserFacingError(""), defaults)).toBe(
			"default-Unknown",
		);
		expect(actionErrorText("x", defaults)).toBe("default-Unknown");
	});

	it("is silent when there is no error", () => {
		expect(optionalErrorText(null, defaults)).toBeNull();
		expect(optionalErrorText(new Error("raw"), defaults)).toBe(
			"default-Unknown",
		);
	});
});

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { describe, expect, it } from "vitest";
import en from "@/messages/en.json";
import zhTW from "@/messages/zh-TW.json";
import { CodedError } from "../../errors/coded";
import { defaultErrorTextFor } from "../../i18n/ui-text";
import { actionErrorText, optionalErrorText } from "../error-text";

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

describe.each([
	["zh-TW", zhTW],
	["en", en],
] as const)("coded errors in %s", (locale, messages) => {
	const texts = defaultErrorTextFor(locale);

	it("shows the sentence of the code in that language", () => {
		expect(actionErrorText(new CodedError("image.loadFailed"), texts)).toBe(
			messages.errors.image.loadFailed,
		);
	});

	it("fills the values into the sentence", () => {
		expect(
			actionErrorText(
				new CodedError("upload.tooLarge", { size: "11.0 MB" }),
				texts,
			),
		).toBe(messages.errors.upload.tooLarge.replace("{size}", "11.0 MB"));
	});
});

describe("actionErrorText", () => {
	const texts = defaultErrorTextFor("zh-TW");

	it("treats anything it does not know as unknown", () => {
		expect(actionErrorText("x", texts)).toBe(texts(Code.Unknown));
		expect(actionErrorText(new Error("raw"), texts)).toBe(texts(Code.Unknown));
	});

	it("is silent when there is no error", () => {
		expect(optionalErrorText(null, texts)).toBeNull();
		expect(optionalErrorText(new Error("raw"), texts)).toBe(
			texts(Code.Unknown),
		);
	});
});

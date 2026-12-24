import { ConnectError } from "@connectrpc/connect";
import { errorText, isNoResponse } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import { CodedError, type ErrorValues } from "@hawkr/api/errors/coded";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";

const ADMIN_ERROR_TEXT = {
	"session.denied": "需要重新登入或權限不足",
	"api.endpointMissing": "API 端點不存在",
	"api.timeout": "請求超時，請檢查網路連線",
	"image.previewUnreadable": "無法讀取圖片預覽。",
	"image.sizeInvalid": "圖片尺寸無效或超過 4,000 萬像素，請先縮小圖片。",
	"image.browserUnsupported": "此瀏覽器無法處理圖片，請換一個瀏覽器再試。",
	"image.processFailed": "圖片處理失敗，請重新選擇。",
	"account.idNotLoaded": "帳號 ID 還沒載入，請重新整理頁面後再試。",
	"account.tooManyPages": "信箱 {email} 對到超過 {pages} 頁的帳號",
	"measure.nothingChanged": "沒有改任何欄位",
} as const;

export type AdminErrorCode = keyof typeof ADMIN_ERROR_TEXT;

export class AdminError extends CodedError<AdminErrorCode> {
	constructor(code: AdminErrorCode, values?: ErrorValues) {
		super(code, values);
	}
}

export class ShownError extends Error {
	override name = "ShownError";
}

export function adminErrorText(
	code: AdminErrorCode,
	values: ErrorValues = {},
): string {
	return ADMIN_ERROR_TEXT[code].replace(/\{(\w+)\}/g, (_, key: string) =>
		String(values[key]),
	);
}

export function localErrorText(caught: unknown): string | undefined {
	if (caught instanceof ShownError) return caught.message;
	if (caught instanceof AdminError)
		return adminErrorText(caught.code, caught.values);
	return undefined;
}

export function errorMessage(err: unknown): string {
	return errorText(err, defaultErrorTextZhTW);
}

export function connectErrorText(caught: unknown, fallback: string): string {
	if (isNoResponse(caught)) return fallback;
	if (caught instanceof Error && !(caught instanceof ConnectError)) {
		return localErrorText(caught) || fallback;
	}
	const failure = submitError(caught, defaultErrorTextZhTW);
	return failure.kind === "message" ? failure.message : errorMessage(caught);
}

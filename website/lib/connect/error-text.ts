import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@hawkr/api/connect/errors";
import { UploadError } from "@hawkr/api/connect/upload";
import { CodedError } from "../errors/coded";
import { MediaRejectedError } from "../errors/media-rejected-error";
import { ServerError } from "../errors/server-error";
import { uploadErrorRef } from "../errors/upload-error-ref";
import type { ErrorTexts } from "../i18n/ui-text";

export function actionErrorText(err: unknown, texts: ErrorTexts): string {
	if (err instanceof ConnectError) return errorText(err, texts);
	if (err instanceof ServerError) return errorText(err.connect, texts);
	if (err instanceof CodedError) return texts.coded(err);
	if (err instanceof MediaRejectedError)
		return texts.uploadRejected(err.reason);
	if (err instanceof UploadError) {
		const ref = uploadErrorRef(err);
		if (ref) return texts.coded(ref);
	}
	return texts(Code.Unknown);
}

export function optionalErrorText(
	err: unknown,
	texts: ErrorTexts,
): string | null {
	return err ? actionErrorText(err, texts) : null;
}

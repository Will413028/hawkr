import { Code, ConnectError } from "@connectrpc/connect";
import { type DefaultErrorText, errorText } from "@hawkr/api/connect/errors";

export function actionErrorText(
	err: unknown,
	defaults: DefaultErrorText,
): string {
	if (err instanceof ConnectError) return errorText(err, defaults);
	return err instanceof Error && err.message
		? err.message
		: defaults(Code.Unknown);
}

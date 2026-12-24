import { Code, ConnectError } from "@connectrpc/connect";
import { type DefaultErrorText, errorText } from "@hawkr/api/connect/errors";
import { UserFacingError } from "../errors/user-facing-error";

export function actionErrorText(
	err: unknown,
	defaults: DefaultErrorText,
): string {
	if (err instanceof ConnectError) return errorText(err, defaults);
	if (err instanceof UserFacingError && err.message) return err.message;
	return defaults(Code.Unknown);
}

export function optionalErrorText(
	err: unknown,
	defaults: DefaultErrorText,
): string | null {
	return err ? actionErrorText(err, defaults) : null;
}

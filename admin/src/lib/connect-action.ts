import { Code, ConnectError } from "@connectrpc/connect";
import {
	classifyError,
	factsFromError,
	isNoResponse,
	userMessage,
} from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import type { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";

export type ConflictText =
	| string
	| ((metadata: Readonly<Record<string, string>>) => string);

export type ActionResult<T = unknown> =
	| { ok: true; value: T }
	| (ActionFailureBase & {
			kind: "message";
			reason?: ErrorReason;
			metadata?: Readonly<Record<string, string>>;
	  })
	| (ActionFailureBase & { kind: "conflict" });

interface ActionFailureBase {
	ok: false;
	text: string;
	code?: Code;
	noResponse: boolean;
}

export function actionErrorText(
	caught: unknown,
	fallback: string,
	conflictText: ConflictText,
): string {
	if (isNoResponse(caught)) return fallback;
	const failure = submitError(caught, defaultErrorTextZhTW);
	if (failure.kind === "conflict") {
		return typeof conflictText === "function"
			? conflictText(failure.metadata)
			: conflictText;
	}
	const text =
		failure.kind === "fields"
			? (failure.message ?? Object.values(failure.fields)[0] ?? fallback)
			: failure.message;
	return text || fallback;
}

export interface RunActionOptions {
	reload?: () => Promise<unknown>;
	fallback: string;
	conflictText: ConflictText;
}

export async function runAction<T>(
	call: () => Promise<T>,
	{ reload, fallback, conflictText }: RunActionOptions,
): Promise<ActionResult<T>> {
	try {
		return { ok: true, value: await call() };
	} catch (caught) {
		const noResponse = isNoResponse(caught);
		const code = noResponse ? undefined : ConnectError.from(caught).code;
		if (
			!noResponse &&
			submitError(caught, defaultErrorTextZhTW).kind === "conflict"
		) {
			const reloaded = reload
				? await reload().then(
						() => true,
						() => false,
					)
				: false;
			const text = reloaded
				? actionErrorText(caught, fallback, conflictText)
				: (userMessage(caught, defaultErrorTextZhTW) ??
					defaultErrorTextZhTW(Code.Aborted));
			return { ok: false, kind: "conflict", text, code, noResponse };
		}
		const text = actionErrorText(caught, fallback, conflictText);
		if (noResponse) return { ok: false, kind: "message", text, noResponse };
		const decision = classifyError(factsFromError(ConnectError.from(caught)));
		if (decision.action === "reason") {
			return {
				ok: false,
				kind: "message",
				text,
				code,
				noResponse,
				reason: decision.reason,
				metadata: decision.metadata,
			};
		}
		return { ok: false, kind: "message", text, code, noResponse };
	}
}

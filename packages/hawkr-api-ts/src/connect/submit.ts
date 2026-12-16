import type { DescMethod } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	classifyError,
	type DefaultErrorText,
	factsFromError,
} from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";

export type SubmitError =
	| { kind: "conflict"; metadata: Readonly<Record<string, string>> }
	| { kind: "fields"; fields: Record<string, string>; message?: string }
	| { kind: "message"; message: string };

export function submitError(
	err: unknown,
	defaults: DefaultErrorText,
	method?: DescMethod,
): SubmitError {
	const e = ConnectError.from(err);
	const d = classifyError(factsFromError(e, method));
	if (d.action === "reason" && d.reason === ErrorReason.VERSION_CONFLICT) {
		return { kind: "conflict", metadata: d.metadata ?? {} };
	}
	if (d.action === "fields" && d.fields) {
		return {
			kind: "fields",
			fields: Object.fromEntries(
				d.fields.map((f) => [
					f.field,
					f.message ?? defaults(Code.InvalidArgument),
				]),
			),
			message: d.message,
		};
	}
	return {
		kind: "message",
		message:
			d.message ?? defaults(e.code === Code.Canceled ? Code.Internal : e.code),
	};
}

export function fieldMessage(
	fields: Record<string, string>,
	...paths: string[]
): string | undefined {
	for (const path of paths) {
		for (const [field, message] of Object.entries(fields)) {
			if (
				field === path ||
				field.startsWith(`${path}.`) ||
				field.startsWith(`${path}[`)
			) {
				return message;
			}
		}
	}
	return undefined;
}

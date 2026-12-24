import {
	type ErrorValues,
	CodedError as SharedCodedError,
	type ErrorRef as SharedErrorRef,
} from "@hawkr/api/errors/coded";
import type messages from "@/messages/zh-TW.json";

type Leaves<T, P extends string = ""> = {
	[K in keyof T & string]: T[K] extends string
		? `${P}${K}`
		: Leaves<T[K], `${P}${K}.`>;
}[keyof T & string];

export type ErrorCode = Leaves<(typeof messages)["errors"]>;

export type ErrorRef = SharedErrorRef<ErrorCode>;

export class CodedError extends SharedCodedError<ErrorCode> {}

export function errorRef(code: ErrorCode, values?: ErrorValues): ErrorRef {
	return { code, values };
}

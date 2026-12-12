import { type DescMethod, isFieldSet, type Message } from "@bufbuild/protobuf";
import { MethodOptions_IdempotencyLevel } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
	LocalizedMessageSchema,
	RetryInfoSchema,
} from "../gen/google/rpc/error_details_pb";
import { ErrorReason } from "../gen/hawkr/common/v1alpha1/error_reason_pb";

export const ERROR_DOMAIN = "hawkr";

export type ErrorAction =
	| "ignore"
	| "retry"
	| "reauthenticate"
	| "reason"
	| "fields"
	| "message";

export interface FieldError {
	field: string;

	message: string | undefined;
}

export interface ErrorFacts {
	code: Code;

	noResponse: boolean;
	idempotency: MethodOptions_IdempotencyLevel;
	hasRequestId: boolean;
	reason?: string;
	reasonDomain?: string;

	metadata: Readonly<Record<string, string>>;
	localizedMessage?: string;
	fieldErrors: FieldError[];
	retryDelayMs?: number;
}

export interface ErrorDecision {
	action: ErrorAction;

	retryDelayMs?: number;
	reason?: ErrorReason;

	metadata?: Readonly<Record<string, string>>;
	fields?: FieldError[];

	message?: string;
}

export function classifyError(f: ErrorFacts): ErrorDecision {
	if (f.code === Code.Canceled) return { action: "ignore" };
	const safe =
		f.idempotency !== MethodOptions_IdempotencyLevel.IDEMPOTENCY_UNKNOWN ||
		f.hasRequestId;
	const retryable =
		f.code === Code.Unavailable ||
		f.noResponse ||
		(f.code === Code.ResourceExhausted && f.retryDelayMs !== undefined) ||
		(f.code === Code.Aborted &&
			f.hasRequestId &&
			f.reasonDomain === ERROR_DOMAIN &&
			f.reason === "REQUEST_IN_PROGRESS");
	if (safe && retryable) {
		return { action: "retry", retryDelayMs: f.retryDelayMs };
	}
	if (f.code === Code.Unauthenticated) return { action: "reauthenticate" };
	const reason =
		f.reasonDomain === ERROR_DOMAIN ? knownReason(f.reason) : undefined;
	if (reason !== undefined) {
		return {
			action: "reason",
			reason,
			metadata: f.metadata,
			message: f.localizedMessage,
		};
	}
	if (f.fieldErrors.length > 0) {
		return {
			action: "fields",
			fields: f.fieldErrors,
			message: f.localizedMessage,
		};
	}
	return { action: "message", message: f.localizedMessage };
}

export type DefaultErrorText = (code: Exclude<Code, Code.Canceled>) => string;

export function userMessage(
	err: unknown,
	defaults: DefaultErrorText,
): string | undefined {
	const e = ConnectError.from(err);
	if (e.code === Code.Canceled) return undefined;
	return e.findDetails(LocalizedMessageSchema)[0]?.message ?? defaults(e.code);
}

export function errorText(err: unknown, defaults: DefaultErrorText): string {
	return userMessage(err, defaults) ?? defaults(Code.Internal);
}

export function factsFromError(
	err: ConnectError,
	method?: DescMethod,
	request?: Message,
): ErrorFacts {
	const info = err.findDetails(ErrorInfoSchema)[0];
	const retry = err.findDetails(RetryInfoSchema)[0]?.retryDelay;
	return {
		code: err.code,
		noResponse: isNoResponse(err),
		idempotency:
			method?.idempotency ?? MethodOptions_IdempotencyLevel.IDEMPOTENCY_UNKNOWN,
		hasRequestId: carriesRequestId(method, request),
		reason: info?.reason,
		reasonDomain: info?.domain,
		metadata: info?.domain === ERROR_DOMAIN ? { ...info.metadata } : {},
		localizedMessage: err.findDetails(LocalizedMessageSchema)[0]?.message,
		fieldErrors: err.findDetails(BadRequestSchema).flatMap((b) =>
			b.fieldViolations.map((v) => ({
				field: v.field,
				message: v.localizedMessage?.message,
			})),
		),
		retryDelayMs:
			retry === undefined
				? undefined
				: Number(retry.seconds) * 1000 + Math.floor(retry.nanos / 1e6),
	};
}

export function metadataList(value: string | undefined): string[] {
	return value === undefined || value === "" ? [] : value.split(",");
}

export function carriesRequestId(
	method: DescMethod | undefined,
	request: Message | undefined,
): boolean {
	const field = method?.input.fields.find((f) => f.name === "request_id");
	return field !== undefined && request !== undefined
		? isFieldSet(request, field)
		: false;
}

function knownReason(name: string | undefined): ErrorReason | undefined {
	if (name === undefined) return undefined;
	const value = (ErrorReason as unknown as Record<string, number>)[name];
	return typeof value === "number" &&
		value !== ErrorReason.ERROR_REASON_UNSPECIFIED
		? value
		: undefined;
}

export function isNoResponse(err: unknown): boolean {
	if (err instanceof TypeError) return true;
	return err instanceof ConnectError && err.cause instanceof TypeError;
}

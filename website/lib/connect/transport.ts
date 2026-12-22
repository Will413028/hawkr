import type { DescMethod, DescService } from "@bufbuild/protobuf";
import {
	Code,
	ConnectError,
	createContextKey,
	type Interceptor,
	type Transport,
} from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { retryInterceptor } from "@hawkr/api/connect/retry";
import { BuyerAppService } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { ChatAppService } from "@hawkr/api/gen/hawkr/chat/v1alpha1/chat_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import {
	AUTH_EXPIRED_EVENT,
	emitAccountSuspended,
	emitSellerSuspended,
} from "@/lib/api/client";
import {
	DelegatedRuntimeTransportError,
	isDelegatedRuntime,
} from "@/lib/api/delegated-runtime";
import {
	DELEGATED_SESSION_HEADER,
	pageSessionId,
} from "@/lib/api/delegated-session-id";
import { getEnv } from "@/lib/config/env";
import { activeLocale } from "@/lib/intl/active-locale";
import type { AppLocale } from "@/lib/intl/locales";

export const FIRST_PARTY_CONNECT_PATH = "/api/connect";

export function connectBaseUrl(
	isBrowser = typeof window !== "undefined",
	pageOrigin: string | undefined = isBrowser && typeof location !== "undefined"
		? location.origin
		: undefined,
): string {
	const e = getEnv();
	if (!isBrowser) return apiHostRoot(e.serverApiBase);
	if (typeof location !== "undefined" && isWorkspacePath(location.pathname)) {
		return FIRST_PARTY_CONNECT_PATH;
	}
	const base = e.apiBaseUrl;
	if (base.startsWith("/")) return FIRST_PARTY_CONNECT_PATH;
	const origin = originOf(base);
	if (origin !== undefined && origin === pageOrigin) {
		return `${origin}${FIRST_PARTY_CONNECT_PATH}`;
	}
	return apiHostRoot(base);
}

function isWorkspacePath(pathname: string | undefined): boolean {
	return pathname === "/adm" || Boolean(pathname?.startsWith("/adm/"));
}

function apiHostRoot(restBase: string): string {
	return restBase.replace(/\/api\/v1\/?$/, "");
}

function originOf(url: string): string | undefined {
	try {
		return new URL(url).origin;
	} catch {
		return undefined;
	}
}

export interface TransportOptions {
	cookie?: string;

	locale?: AppLocale;
}

export interface PublicTransportOptions extends TransportOptions {
	visitorIp?: string;
	noStore?: boolean;
}

function transportLocale(opts: TransportOptions): AppLocale {
	return opts.locale ?? activeLocale();
}

export function acceptLanguageInterceptor(
	locale: () => AppLocale,
): Interceptor {
	return (next) => (req) => {
		req.header.set("Accept-Language", locale());
		return next(req);
	};
}

function languageInterceptor(opts: TransportOptions): Interceptor {
	return acceptLanguageInterceptor(() => transportLocale(opts));
}

export function publicTransport(opts: PublicTransportOptions = {}): Transport {
	const isBrowser = typeof window !== "undefined";
	return createConnectTransport({
		baseUrl: connectBaseUrl(isBrowser),
		useHttpGet: !opts.noStore,
		defaultTimeoutMs: getEnv().apiTimeoutMs,
		fetch: publicFetch(isBrowser, opts.visitorIp, opts.noStore),
		interceptors: [
			languageInterceptor(opts),
			reportInterceptor(),
			retryInterceptor({ server: !isBrowser }),
		],
	});
}

export function optionalAuthTransport(
	opts: PublicTransportOptions = {},
): Transport {
	const isBrowser = typeof window !== "undefined";
	return createConnectTransport({
		baseUrl: connectBaseUrl(isBrowser),
		useHttpGet: true,
		defaultTimeoutMs: getEnv().apiTimeoutMs,
		fetch: optionalAuthFetch(isBrowser, opts.visitorIp),
		interceptors: [
			languageInterceptor(opts),
			reportInterceptor(),
			retryInterceptor({ server: !isBrowser }),
		],
	});
}

function optionalAuthFetch(
	isBrowser: boolean,
	visitorIp: string | undefined,
): typeof fetch {
	if (!isBrowser) return publicFetch(false, visitorIp);
	return (input, init) =>
		fetchOnPage(input, {
			...init,
			credentials: "include",
			cache: "no-store",
		});
}

export function authedTransport(opts: TransportOptions = {}): Transport {
	const isBrowser = typeof window !== "undefined";
	return delegatedGuard(
		createConnectTransport({
			baseUrl: connectBaseUrl(isBrowser),
			useHttpGet: true,
			defaultTimeoutMs: getEnv().apiTimeoutMs,
			fetch: authedFetch(isBrowser, opts.cookie),
			interceptors: [
				languageInterceptor(opts),
				reportInterceptor(sentryCapture("authed")),
				authExpiredInterceptor(),
				suspensionInterceptor(),
				retryInterceptor({ server: !isBrowser }),
			],
		}),
	);
}

export const DELEGATED_CONNECT_PATH = "/adm/api/connect";

export const DELEGATED_BATCH_TIMEOUT_MS = 60_000;

export function delegatedTransport(opts: TransportOptions = {}): Transport {
	return createConnectTransport({
		baseUrl: DELEGATED_CONNECT_PATH,
		defaultTimeoutMs: Math.max(
			getEnv().apiTimeoutMs,
			DELEGATED_BATCH_TIMEOUT_MS,
		),
		fetch: delegatedFetch(),
		interceptors: [
			languageInterceptor({ locale: "zh-TW", ...opts }),
			reportInterceptor(sentryCapture("authed")),
			retryInterceptor({ server: false }),
		],
	});
}

function delegatedFetch(): typeof fetch {
	return async (input, init) => {
		const headers = new Headers(init?.headers);
		headers.set("X-Requested-With", "XMLHttpRequest");
		const sessionId = pageSessionId();
		if (sessionId) headers.set(DELEGATED_SESSION_HEADER, sessionId);
		return fetchBehindAccess(input, { ...init, headers, cache: "no-store" });
	};
}

async function fetchBehindAccess(
	input: RequestInfo | URL,
	init: RequestInit,
): Promise<Response> {
	const response = await fetch(input, {
		...init,
		credentials: "same-origin",
		redirect: "manual",
	});
	if (
		response.type === "opaqueredirect" ||
		(response.status >= 300 && response.status < 400)
	) {
		throw new ConnectError(
			"delegated session is signed out",
			Code.Unauthenticated,
		);
	}
	return response;
}

function fetchOnPage(
	input: RequestInfo | URL,
	init: RequestInit,
): Promise<Response> {
	return typeof location !== "undefined" && isWorkspacePath(location.pathname)
		? fetchBehindAccess(input, init)
		: fetch(input, init);
}

export function streamTransport(opts: TransportOptions = {}): Transport {
	const isBrowser = typeof window !== "undefined";
	return delegatedGuard(
		createConnectTransport({
			baseUrl: connectBaseUrl(isBrowser),
			fetch: authedFetch(isBrowser, opts.cookie),
			interceptors: [
				languageInterceptor(opts),
				reportInterceptor(sentryCapture("authed")),
				authExpiredInterceptor(),
				suspensionInterceptor(),
			],
		}),
	);
}

export function browserTransport(opts: TransportOptions = {}): Transport {
	const pub = publicTransport(opts);
	const authed = authedTransport(opts);
	const pick = (method: DescMethod) =>
		isAppService(method.parent) ? authed : pub;
	return {
		unary: (method, signal, timeoutMs, header, input, contextValues) =>
			pick(method).unary(
				method,
				signal,
				timeoutMs,
				header,
				input,
				contextValues,
			),
		stream: (method, signal, timeoutMs, header, input, contextValues) =>
			pick(method).stream(
				method,
				signal,
				timeoutMs,
				header,
				input,
				contextValues,
			),
	};
}

function isAppService(service: DescService): boolean {
	return service.name.endsWith("AppService");
}

function delegatedGuard(inner: Transport): Transport {
	const refuse = (method: DescMethod) =>
		Promise.reject(
			new DelegatedRuntimeTransportError(
				`/${method.parent.typeName}/${method.name}`,
			),
		);
	return {
		unary: (method, signal, timeoutMs, header, input, contextValues) =>
			isDelegatedRuntime()
				? refuse(method)
				: inner.unary(method, signal, timeoutMs, header, input, contextValues),
		stream: (method, signal, timeoutMs, header, input, contextValues) =>
			isDelegatedRuntime()
				? refuse(method)
				: inner.stream(method, signal, timeoutMs, header, input, contextValues),
	};
}

function authedFetch(isBrowser: boolean, cookie?: string): typeof fetch {
	return async (input, init) => {
		const headers = new Headers(init?.headers);
		const method = init?.method ?? "GET";
		if (!isBrowser && cookie && (method === "GET" || method === "HEAD")) {
			headers.set("Cookie", cookie);
		}
		return fetch(input, {
			...init,
			headers,
			credentials: "include",
			...(isBrowser ? { cache: "no-store" as const } : {}),
		});
	};
}

export const SUPPRESS_AUTH_EXPIRED = createContextKey(false, {
	description: "suppress AUTH_EXPIRED_EVENT",
});

type SuspensionEmit = (detail: { path: string; message: string }) => void;

const procedureKey = (service: DescService, method: DescMethod) =>
	`${service.typeName}/${method.name}`;

export const BACKGROUND_WRITE_METHODS: ReadonlySet<string> = new Set([
	procedureKey(BuyerAppService, BuyerAppService.method.recordVisit),
	procedureKey(ChatAppService, ChatAppService.method.markConversationRead),
]);

export function suspensionInterceptor(
	emitSeller: SuspensionEmit = emitSellerSuspended,
	emitAccount: SuspensionEmit = emitAccountSuspended,
): Interceptor {
	return (next) => async (req) => {
		try {
			return await next(req);
		} catch (raw) {
			const err = ConnectError.from(raw);
			if (isAppService(req.service)) {
				const d = classifyError(
					factsFromError(err, req.method, req.stream ? undefined : req.message),
				);
				if (d.action === "reason") {
					const detail = {
						path: `/${req.service.typeName}/${req.method.name}`,
						message: d.message ?? err.rawMessage,
					};
					if (d.reason === ErrorReason.SELLER_SUSPENDED) {
						emitSeller(detail);
					} else if (
						d.reason === ErrorReason.ACCOUNT_SUSPENDED &&
						!BACKGROUND_WRITE_METHODS.has(procedureKey(req.service, req.method))
					) {
						emitAccount(detail);
					}
				}
			}
			throw raw;
		}
	};
}

export function authExpiredInterceptor(
	emit: (detail: { path: string; message: string }) => void = emitAuthExpired,
): Interceptor {
	return (next) => async (req) => {
		try {
			return await next(req);
		} catch (raw) {
			const err = ConnectError.from(raw);
			if (
				err.code === Code.Unauthenticated &&
				isAppService(req.service) &&
				!req.contextValues.get(SUPPRESS_AUTH_EXPIRED)
			) {
				emit({
					path: `/${req.service.typeName}/${req.method.name}`,
					message: err.rawMessage || "Unauthorized",
				});
			}
			throw raw;
		}
	};
}

function emitAuthExpired(detail: { path: string; message: string }): void {
	if (
		typeof window === "undefined" ||
		typeof window.dispatchEvent !== "function"
	)
		return;
	window.dispatchEvent(new CustomEvent(AUTH_EXPIRED_EVENT, { detail }));
}

function publicFetch(
	isBrowser: boolean,
	visitorIp?: string,
	noStore?: boolean,
): typeof fetch {
	return async (input, init) => {
		const headers = new Headers(init?.headers);
		if (!isBrowser) {
			const { signOriginAuth, ORIGIN_AUTH_HEADER } = await import(
				"@/lib/api/origin-auth.server"
			);
			const attestation = await signOriginAuth({
				method: init?.method ?? "GET",
				url: requestUrl(input),
				visitorIp,
			});
			if (attestation) headers.set(ORIGIN_AUTH_HEADER, attestation);
		}
		return fetchOnPage(input, {
			...init,
			headers,
			credentials: "omit",
			...(noStore ? { cache: "no-store" as const } : {}),
		});
	};
}

function requestUrl(input: RequestInfo | URL): string {
	if (typeof input === "string") return input;
	return input instanceof URL ? input.href : input.url;
}

const REPORTED_CODES = new Set([
	Code.Unknown,
	Code.Internal,
	Code.DataLoss,
	Code.Unavailable,
	Code.DeadlineExceeded,
	Code.Unimplemented,
]);
const REPORT_DEDUP_MS = 30_000;
const recentFailures = new Map<string, number>();

export function __resetConnectReportDedupForTest(): void {
	recentFailures.clear();
}

export function reportInterceptor(
	capture: (err: ConnectError, context: FailureContext) => void = sentryCapture(
		"public",
	),
): Interceptor {
	return (next) => async (req) => {
		try {
			return await next(req);
		} catch (raw) {
			const err = ConnectError.from(raw);
			if (REPORTED_CODES.has(err.code)) {
				const facts = factsFromError(err, req.method);
				if (!facts.noResponse) {
					const context = {
						procedure: `/${req.service.typeName}/${req.method.name}`,
						method: req.requestMethod,
						code: Code[err.code],
						traceId: err.metadata.get("x-trace-id") ?? "no-trace",
					};
					const key = Object.values(context).join(":");
					const now = Date.now();
					const last = recentFailures.get(key);
					if (last === undefined || now - last >= REPORT_DEDUP_MS) {
						recentFailures.set(key, now);
						capture(err, context);
					}
				}
			}
			throw raw;
		}
	};
}

export interface FailureContext {
	procedure: string;
	method: string;
	code: string;
	traceId: string;
}

function sentryCapture(
	mode: "public" | "authed",
): (err: ConnectError, c: FailureContext) => void {
	return (err, c) => {
		void import("@sentry/nextjs")
			.then((Sentry) => {
				Sentry.captureException?.(err, {
					fingerprint: ["api-connect", c.procedure, c.code],
					tags: {
						api_endpoint: c.procedure,
						api_method: c.method,
						api_mode: mode,
						connect_code: c.code,
					},
				});
			})
			.catch(() => {});
	};
}

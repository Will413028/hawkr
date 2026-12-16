import { ConnectError } from "@connectrpc/connect";
import type { WatchRunResponse } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	failureCode,
	failureRetryable,
	type ProcurementFailureCode,
} from "./errors";

export const MAX_ATTEMPTS = 5;
export const BACKOFF_CAP_MS = 16_000;

export const HEALTHY_STREAM_MS = 5_000;

export const MAX_SEEN_CURSORS = 4096;

export interface WatchRunRequest {
	runId: string;
	cursor: string;
}

export type WatchOpen = (
	request: WatchRunRequest,
	signal: AbortSignal,
) => AsyncIterable<WatchRunResponse>;

export interface WatchDeps {
	random?: () => number;
	setTimer?: (fn: () => void, ms: number) => unknown;
	clearTimer?: (t: unknown) => void;
	now?: () => number;
}

export type WatchOutcome =
	| { kind: "finished" }
	| { kind: "resync"; reason: "REPLAY_CURSOR_EXPIRED" | "REPLAY_CURSOR_AHEAD" }
	| { kind: "failed"; error: unknown; code: ProcurementFailureCode }
	| { kind: "exhausted"; error: unknown }
	| { kind: "aborted" };

export interface WatchRunOptions {
	open: WatchOpen;
	runId: string;
	signal: AbortSignal;
	onEvent: (event: WatchRunResponse) => void;
	deps?: WatchDeps;
}

type StreamEnd =
	| { kind: "ended" }
	| { kind: "finished" }
	| { kind: "error"; error: unknown };

function isTransient(code: ProcurementFailureCode, err: ConnectError): boolean {
	return (
		code === "NETWORK_ERROR" || code === "SERVER_ERROR" || failureRetryable(err)
	);
}

export async function watchRun(opts: WatchRunOptions): Promise<WatchOutcome> {
	const { open, runId, signal, onEvent } = opts;
	const random = opts.deps?.random ?? Math.random;
	const setTimer =
		opts.deps?.setTimer ?? ((fn: () => void, ms: number) => setTimeout(fn, ms));
	const clearTimer =
		opts.deps?.clearTimer ??
		((t: unknown) => clearTimeout(t as ReturnType<typeof setTimeout>));
	const now = opts.deps?.now ?? Date.now;

	let cursor = "";
	const seen = new Set<string>();
	const remember = (value: string) => {
		seen.delete(value);
		seen.add(value);
		while (seen.size > MAX_SEEN_CURSORS) {
			const oldest = seen.values().next().value;
			if (oldest === undefined) break;
			seen.delete(oldest);
		}
	};

	const sleep = (ms: number) =>
		new Promise<void>((resolve) => {
			const onAbort = () => {
				clearTimer(timer);
				resolve();
			};
			const timer = setTimer(() => {
				signal.removeEventListener("abort", onAbort);
				resolve();
			}, ms);
			signal.addEventListener("abort", onAbort, { once: true });
		});

	let failures = 0;
	while (!signal.aborted) {
		const connection = new AbortController();
		const relay = () => connection.abort();
		signal.addEventListener("abort", relay, { once: true });
		const startedAt = now();
		let progressed = false;
		let end: StreamEnd = { kind: "ended" };
		try {
			const iterator = open({ runId, cursor }, connection.signal)[
				Symbol.asyncIterator
			]();
			while (true) {
				let next: IteratorResult<WatchRunResponse>;
				try {
					next = await iterator.next();
				} catch (error) {
					end = { kind: "error", error };
					break;
				}
				if (next.done) break;
				if (signal.aborted) return { kind: "aborted" };
				const event = next.value;
				if (event.cursor !== "") {
					if (seen.has(event.cursor)) continue;
					remember(event.cursor);
					cursor = event.cursor;
				}
				progressed = true;
				onEvent(event);
				if (event.event.case === "finished") {
					end = { kind: "finished" };
					break;
				}
			}
		} catch (error) {
			end = { kind: "error", error };
		} finally {
			signal.removeEventListener("abort", relay);
			connection.abort();
		}

		if (signal.aborted) return { kind: "aborted" };
		if (end.kind === "finished") return { kind: "finished" };

		const healthy = progressed || now() - startedAt >= HEALTHY_STREAM_MS;
		if (end.kind === "error") {
			const err = ConnectError.from(end.error);
			const code = failureCode(err);
			if (code === "REPLAY_CURSOR_EXPIRED" || code === "REPLAY_CURSOR_AHEAD") {
				return { kind: "resync", reason: code };
			}
			if (!isTransient(code, err)) {
				return { kind: "failed", error: end.error, code };
			}
		}

		if (healthy && end.kind === "ended") {
			failures = 0;
			continue;
		}
		failures = healthy ? 1 : failures + 1;
		if (failures >= MAX_ATTEMPTS) {
			return {
				kind: "exhausted",
				error: end.kind === "error" ? end.error : undefined,
			};
		}
		const ceiling = Math.min(BACKOFF_CAP_MS, 1000 * 2 ** (failures - 1));
		await sleep(Math.floor(random() * ceiling));
	}
	return { kind: "aborted" };
}

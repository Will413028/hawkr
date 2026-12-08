import { Code, ConnectError } from "@connectrpc/connect";
import { factsFromError } from "@hawkr/api/connect/errors";
import {
	type NotificationAudience,
	SellerWorkspaceChange,
	type WatchNotificationsResponse,
} from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { notificationStreamClient } from "@/lib/connect/notification";
import type { SseConnectionStatus } from "@/lib/sse/client";

export const MAX_ATTEMPTS = 5;

export const BACKOFF_CAP_MS = 16_000;

export type NotificationSignal =
	| {
			type: "inbox";
			unreadCount: number;
			latestInboxItemId?: string;
			newInboxItemIds: string[];
			newItemsTruncated: boolean;
			hints: number[];
	  }
	| { type: "sellerWorkspace"; change: "order" | "afterSale" }
	| { type: "reconnected"; afterAbnormalEnd: boolean };

export type OpenWatch = (
	audience: NotificationAudience,
	signal: AbortSignal,
) => AsyncIterable<WatchNotificationsResponse>;

export interface WatchDeps {
	open?: OpenWatch;

	random?: () => number;
	setTimer?: (fn: () => void, ms: number) => unknown;
	clearTimer?: (t: unknown) => void;
	isOnline?: () => boolean;
}

export interface WatchHandle {
	stop(): void;

	resume(): void;
}

function isTerminal(code: Code): boolean {
	return (
		code === Code.Unauthenticated ||
		code === Code.PermissionDenied ||
		code === Code.NotFound ||
		code === Code.FailedPrecondition
	);
}

const defaultOpen: OpenWatch = async function* (audience, signal) {
	const client = notificationStreamClient();
	for await (const res of client.watchNotifications({ audience }, { signal })) {
		yield res;
	}
};

export function watchNotifications(
	audience: NotificationAudience,
	onSignal: (s: NotificationSignal) => void,
	onStatus: (s: SseConnectionStatus) => void,
	deps: WatchDeps = {},
): WatchHandle {
	const open = deps.open ?? defaultOpen;
	const random = deps.random ?? Math.random;
	const setTimer = deps.setTimer ?? ((fn, ms) => setTimeout(fn, ms));
	const clearTimer =
		deps.clearTimer ??
		((t) => clearTimeout(t as ReturnType<typeof setTimeout>));
	const isOnline =
		deps.isOnline ??
		(() => typeof navigator === "undefined" || navigator.onLine !== false);

	let stopped = false;
	let abort: AbortController | null = null;
	let wake: (() => void) | null = null;
	let status: SseConnectionStatus = "idle";
	const setStatus = (s: SseConnectionStatus) => {
		if (s === status) return;
		status = s;
		onStatus(s);
	};
	const sleep = (ms: number) =>
		new Promise<void>((resolve) => {
			const t = setTimer(() => {
				wake = null;
				resolve();
			}, ms);
			wake = () => {
				clearTimer(t);
				wake = null;
				resolve();
			};
		});
	const waitForResume = () =>
		new Promise<void>((resolve) => {
			wake = () => {
				wake = null;
				resolve();
			};
		});

	type Outcome =
		| { kind: "ended"; gotFrame: boolean }
		| { kind: "terminal" }
		| { kind: "error"; gotFrame: boolean; retryDelayMs?: number };

	let everConnected = false;
	let lastEndAbnormal = false;
	const runOnce = async (): Promise<Outcome> => {
		const ac = new AbortController();
		abort = ac;
		let gotFrame = false;
		try {
			for await (const res of open(audience, ac.signal)) {
				if (!gotFrame) {
					gotFrame = true;
					setStatus("connected");
					if (everConnected)
						onSignal({
							type: "reconnected",
							afterAbnormalEnd: lastEndAbnormal,
						});
					everConnected = true;
				}
				const e = res.event;
				if (e.case === "inbox") {
					onSignal({
						type: "inbox",
						unreadCount: e.value.unreadCount,
						latestInboxItemId: e.value.latestInboxItemId,
						newInboxItemIds: [...e.value.newInboxItemIds],
						newItemsTruncated: e.value.newItemsTruncated,
						hints: [...e.value.stateRefreshHints],
					});
				} else if (e.case === "sellerWorkspace") {
					const change = e.value.change;
					if (change === SellerWorkspaceChange.ORDER) {
						onSignal({ type: "sellerWorkspace", change: "order" });
					} else if (change === SellerWorkspaceChange.AFTER_SALE) {
						onSignal({ type: "sellerWorkspace", change: "afterSale" });
					}
				}
			}
			return { kind: "ended", gotFrame };
		} catch (err) {
			if (stopped) return { kind: "ended", gotFrame };
			const e = ConnectError.from(err);
			if (isTerminal(e.code)) return { kind: "terminal" };
			return {
				kind: "error",
				gotFrame,
				retryDelayMs:
					e.code === Code.ResourceExhausted
						? factsFromError(e).retryDelayMs
						: undefined,
			};
		} finally {
			abort = null;
		}
	};

	const loop = async () => {
		let failures = 0;
		while (!stopped) {
			setStatus("connecting");
			const outcome = await runOnce();
			if (stopped) return;
			lastEndAbnormal = !(outcome.kind === "ended" && outcome.gotFrame);
			if (outcome.kind === "terminal") {
				setStatus("unavailable");
				return;
			}
			if (outcome.kind === "ended" && outcome.gotFrame) {
				failures = 0;
				continue;
			}
			if (outcome.gotFrame) failures = 0;
			if (!isOnline()) {
				setStatus("offline");
				await waitForResume();
				failures = 0;
				continue;
			}
			failures++;
			if (failures >= MAX_ATTEMPTS) {
				setStatus("unavailable");
				await waitForResume();
				failures = 0;
				continue;
			}
			const ceiling = Math.min(BACKOFF_CAP_MS, 1000 * 2 ** (failures - 1));
			const serverDelay =
				outcome.kind === "error" ? outcome.retryDelayMs : undefined;
			await sleep(serverDelay ?? Math.floor(random() * ceiling));
		}
	};
	void loop();

	return {
		stop() {
			stopped = true;
			abort?.abort();
			wake?.();
			setStatus("idle");
		},
		resume() {
			wake?.();
		},
	};
}

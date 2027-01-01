// @vitest-environment jsdom

import { StateRefreshHint } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { act, cleanup, render } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	NOTIFICATION_SIGNAL_EVENT,
	SELLER_WORKSPACE_SIGNAL_EVENT,
} from "@/lib/notifications/events";
import type { NotificationSignal } from "@/lib/notifications/watch";

const mocks = vi.hoisted(() => ({
	watches: [] as Array<{
		audience: number;
		onSignal: (s: unknown) => void;
		onStatus: (s: string) => void;
		stop: ReturnType<typeof vi.fn>;
		resume: ReturnType<typeof vi.fn>;
	}>,
	fetchUnreadCount: vi.fn(async () => 0),
	invalidateNotificationLists: vi.fn(async (..._args: unknown[]) => {}),
	invalidateQueries: vi.fn(async (..._args: unknown[]) => {}),
}));

vi.mock("@/lib/notifications/watch", () => ({
	watchNotifications: (
		audience: number,
		onSignal: (s: unknown) => void,
		onStatus: (s: string) => void,
	) => {
		const handle = {
			audience,
			onSignal,
			onStatus,
			stop: vi.fn(),
			resume: vi.fn(),
		};
		mocks.watches.push(handle);
		return { stop: handle.stop, resume: handle.resume };
	},
}));
vi.mock("@tanstack/react-query", () => {
	const client = { invalidateQueries: mocks.invalidateQueries };
	return { useQueryClient: () => client };
});
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ activeRole: "seller", status: "signedIn" }),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => {
	const identity = { accountId: "acc-1", activeRole: "seller" };
	return { useQueryIdentity: () => identity };
});
vi.mock("@/lib/notifications/cache", () => ({
	invalidateNotificationLists: mocks.invalidateNotificationLists,
}));
vi.mock("@/lib/notifications/inbox", () => ({
	audienceForRole: () => 2,
	fetchUnreadCount: mocks.fetchUnreadCount,
}));

import {
	NotificationUnreadProvider,
	useNotificationStreamStatus,
	useNotificationUnread,
} from "./unread-context";

let unreadRenders = 0;
let statusRenders = 0;
let setUnreadCount: (next: number) => void = () => {};
let unreadCount = 0;
function UnreadRenderProbe() {
	const unread = useNotificationUnread();
	setUnreadCount = unread.setCount;
	unreadCount = unread.count;
	unreadRenders += 1;
	return null;
}
function StatusRenderProbe() {
	useNotificationStreamStatus();
	statusRenders += 1;
	return null;
}

let status = "";
function StatusProbe() {
	status = useNotificationStreamStatus();
	return null;
}

function mount(...children: React.ReactElement[]) {
	render(
		React.createElement(
			NotificationUnreadProvider,
			null,
			React.createElement(StatusProbe),
			...children,
		),
	);
	const watch = mocks.watches.at(-1);
	if (!watch) throw new Error("the provider opened no stream");
	return watch;
}

const inbox = (unread: number): NotificationSignal => ({
	type: "inbox",
	unreadCount: unread,
	newInboxItemIds: [],
	newItemsTruncated: false,
	hints: [],
});
const reconnected = (afterAbnormalEnd: boolean): NotificationSignal => ({
	type: "reconnected",
	afterAbnormalEnd,
});

describe("NotificationUnreadProvider 持有通知串流並分派訊號", () => {
	beforeEach(() => {
		mocks.watches.length = 0;
		mocks.fetchUnreadCount.mockClear();
		mocks.invalidateNotificationLists.mockClear();
		mocks.invalidateQueries.mockClear();
	});
	afterEach(() => {
		cleanup();
	});

	it("整個 provider 只開一條通知連線，受眾跟著工作區", () => {
		const watch = mount();
		expect(mocks.watches).toHaveLength(1);
		expect(watch.audience).toBe(2);
	});

	it("收到收件匣訊號後重拉作用中的列表，並以訊號的未讀數為準", async () => {
		const watch = mount(React.createElement(UnreadRenderProbe));
		await act(async () => {});
		expect(mocks.invalidateNotificationLists).not.toHaveBeenCalled();

		await act(async () => watch.onSignal(inbox(3)));
		expect(mocks.invalidateNotificationLists).toHaveBeenCalledTimes(1);
		expect(mocks.invalidateNotificationLists.mock.calls[0]?.[2]).toBe("active");
		expect(unreadCount).toBe(3);
	});

	it("售後提示讓買家的訂單與售後查詢失效", async () => {
		const watch = mount();
		await act(async () => watch.onSignal(inbox(1)));
		expect(mocks.invalidateQueries).not.toHaveBeenCalled();

		await act(async () =>
			watch.onSignal({
				...inbox(2),
				hints: [StateRefreshHint.AFTER_SALE],
			} as NotificationSignal),
		);
		const keys = mocks.invalidateQueries.mock.calls.map(
			(call) => (call[0] as { queryKey: unknown[] }).queryKey,
		);
		expect(keys).toHaveLength(2);
		expect(keys[0]).toContain("buyer");
		expect(keys[1]).toContain("after-sales");
	});

	it("收件匣訊號的新通知 ID 與截斷旗標原樣轉發給訂閱者", async () => {
		const details: unknown[] = [];
		const listener = (e: Event) => details.push((e as CustomEvent).detail);
		window.addEventListener(NOTIFICATION_SIGNAL_EVENT, listener);
		try {
			const watch = mount();
			await act(async () => {});
			await act(async () =>
				watch.onSignal({
					...inbox(2),
					newInboxItemIds: ["5", "4"],
					newItemsTruncated: true,
				}),
			);
			expect(details[0]).toMatchObject({
				newInboxItemIds: ["5", "4"],
				newItemsTruncated: true,
			});
		} finally {
			window.removeEventListener(NOTIFICATION_SIGNAL_EVENT, listener);
		}
	});

	it("異常斷線後重連，補讀一次列表（連同第一個 frame 也只拉一次）", async () => {
		const watch = mount();
		await act(async () => {});
		const readsBefore = mocks.fetchUnreadCount.mock.calls.length;

		await act(async () => watch.onSignal(reconnected(true)));
		expect(mocks.invalidateNotificationLists).toHaveBeenCalledTimes(1);
		expect(mocks.fetchUnreadCount.mock.calls.length).toBeGreaterThan(
			readsBefore,
		);

		mocks.invalidateNotificationLists.mockClear();
		await act(async () => {
			watch.onSignal(reconnected(true));
			watch.onSignal(inbox(1));
		});
		expect(mocks.invalidateNotificationLists).toHaveBeenCalledTimes(1);
	});

	it("異常斷線後重連，對狀態重讀訂閱者廣播全部提示", async () => {
		const detail: Array<{ hints: number[] }> = [];
		const listener = (e: Event) =>
			detail.push((e as CustomEvent<{ hints: number[] }>).detail);
		window.addEventListener(NOTIFICATION_SIGNAL_EVENT, listener);
		try {
			const watch = mount();
			await act(async () => {});
			await act(async () => watch.onSignal(reconnected(false)));
			expect(detail).toHaveLength(0);
			await act(async () => watch.onSignal(reconnected(true)));
			expect(detail).toHaveLength(1);
			expect(detail[0]).not.toHaveProperty("unreadCount");
			expect([...detail[0].hints].sort()).toEqual(
				[
					StateRefreshHint.ORDER,
					StateRefreshHint.AFTER_SALE,
					StateRefreshHint.SELLER_STATUS,
				].sort(),
			);
		} finally {
			window.removeEventListener(NOTIFICATION_SIGNAL_EVENT, listener);
		}
	});

	it("賣家工作區訊號與異常重連由同一條串流轉發，且只開一條", async () => {
		const kinds: string[] = [];
		const listener = (e: Event) =>
			kinds.push((e as CustomEvent<{ kind: string }>).detail.kind);
		window.addEventListener(SELLER_WORKSPACE_SIGNAL_EVENT, listener);
		try {
			const watch = mount();
			await act(async () => {});
			await act(async () => {
				watch.onSignal({ type: "sellerWorkspace", change: "order" });
				watch.onSignal(reconnected(false));
				watch.onSignal(reconnected(true));
			});
			expect(kinds).toEqual(["change", "reconnected"]);
			expect(mocks.watches).toHaveLength(1);
		} finally {
			window.removeEventListener(SELLER_WORKSPACE_SIGNAL_EVENT, listener);
		}
	});

	it("壽命到期的正常結束再重連，不補讀", async () => {
		const watch = mount();
		await act(async () => {});
		const readsBefore = mocks.fetchUnreadCount.mock.calls.length;

		await act(async () => watch.onSignal(reconnected(false)));
		expect(mocks.invalidateNotificationLists).not.toHaveBeenCalled();
		expect(mocks.fetchUnreadCount.mock.calls.length).toBe(readsBefore);
	});

	it("連線狀態變成 unavailable 時補讀一次；狀態 hook 讀得到", async () => {
		const watch = mount();
		act(() => watch.onStatus("connected"));
		expect(status).toBe("connected");
		const readsBefore = mocks.fetchUnreadCount.mock.calls.length;
		await act(async () => watch.onStatus("unavailable"));
		expect(status).toBe("unavailable");
		const readsAfterFirst = mocks.fetchUnreadCount.mock.calls.length;
		expect(readsAfterFirst).toBeGreaterThan(readsBefore);
		expect(mocks.invalidateNotificationLists).toHaveBeenCalledTimes(1);
		await act(async () => watch.onStatus("unavailable"));
		expect(mocks.fetchUnreadCount.mock.calls.length).toBe(readsAfterFirst);
	});
});

describe("通知串流的恢復時機", () => {
	const events: Array<[string, () => void]> = [
		["focus", () => window.dispatchEvent(new Event("focus"))],
		["online", () => window.dispatchEvent(new Event("online"))],
		[
			"visibilitychange",
			() => document.dispatchEvent(new Event("visibilitychange")),
		],
	];
	const setHidden = (hidden: boolean) =>
		Object.defineProperty(document, "hidden", {
			configurable: true,
			get: () => hidden,
		});

	beforeEach(() => {
		mocks.watches.length = 0;
	});
	afterEach(() => {
		cleanup();
		Reflect.deleteProperty(document, "hidden");
	});

	it.each(events)("分頁可見時 %s 恢復串流", (_name, fire) => {
		const watch = mount();
		setHidden(false);
		fire();
		expect(watch.resume).toHaveBeenCalledTimes(1);
	});

	it.each(events)("分頁隱藏時 %s 不動", (_name, fire) => {
		const watch = mount();
		setHidden(true);
		fire();
		expect(watch.resume).not.toHaveBeenCalled();
	});
});

describe("連線狀態與未讀數各自的 context", () => {
	afterEach(cleanup);

	it("狀態變化不重繪未讀數的消費端，未讀數變化不重繪狀態的消費端", async () => {
		unreadRenders = 0;
		statusRenders = 0;
		const watch = mount(
			React.createElement(UnreadRenderProbe),
			React.createElement(StatusRenderProbe),
		);
		await act(async () => {});

		const unreadBefore = unreadRenders;
		const statusBefore = statusRenders;
		act(() => watch.onStatus("connected"));
		expect(statusRenders).toBeGreaterThan(statusBefore);
		expect(unreadRenders).toBe(unreadBefore);

		const statusMid = statusRenders;
		act(() => setUnreadCount(7));
		expect(unreadRenders).toBeGreaterThan(unreadBefore);
		expect(statusRenders).toBe(statusMid);
	});
});

describe("useNotificationStreamStatus 在 provider 之外", () => {
	afterEach(cleanup);

	it("是 idle", () => {
		render(React.createElement(StatusProbe));
		expect(status).toBe("idle");
	});
});

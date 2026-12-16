import type { SseConnectionStatus } from "@/lib/sse/client";

const MESSAGES: Partial<Record<SseConnectionStatus, string>> = {
	unavailable:
		"即時更新已暫停，新訂單與狀態變更不會自動出現。請按上方「重新整理」取得最新資料。",
	offline: "網路連線中斷，即時更新已暫停。恢復連線後會自動繼續同步。",
};

export function RealtimeSyncNotice({
	status,
}: {
	status: SseConnectionStatus;
}) {
	const message = MESSAGES[status];
	if (!message) return null;
	return (
		<p
			role="status"
			className="m-0 flex items-center gap-2 rounded-hkui-md bg-warning-50 px-3.5 py-2.5 text-[0.8125rem] font-semibold text-warning-700 dark:bg-[#a9842c]/26 dark:text-[#d6c27e]"
		>
			<span
				className="inline-block h-1.5 w-1.5 shrink-0 rounded-full bg-warning-700 dark:bg-[#d6c27e]"
				aria-hidden="true"
			/>
			{message}
		</p>
	);
}

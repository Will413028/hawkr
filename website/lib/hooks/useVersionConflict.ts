"use client";

import * as React from "react";

export const VERSION_CONFLICT_RELOAD_FAILED =
	"無法載入最新版本，請重新整理後再試。";

export function versionConflictNotice(
	subject: string,
	action = "儲存",
): string {
	return `${subject}已在其他地方更新，已載入最新版本，你輸入的內容仍保留，請確認後再${action}。`;
}

interface Options<T> {
	reload: () => Promise<T>;

	adopt: (latest: T) => string | undefined;

	notify: (message: string) => void;

	notice: string;
}

export function useVersionConflict<T>(
	options: Options<T>,
): (notice?: string) => Promise<boolean> {
	const latest = React.useRef(options);
	latest.current = options;
	return React.useCallback(async (notice?: string) => {
		const { reload, adopt, notify, notice: defaultNotice } = latest.current;
		let fresh: T;
		try {
			fresh = await reload();
		} catch {
			notify(VERSION_CONFLICT_RELOAD_FAILED);
			return false;
		}
		notify(adopt(fresh) ?? notice ?? defaultNotice);
		return true;
	}, []);
}

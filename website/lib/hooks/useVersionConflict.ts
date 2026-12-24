"use client";

import * as React from "react";
import { errorRef } from "@/lib/errors/coded";
import { useErrorRefText } from "@/lib/i18n/ui-text";

interface Options<T> {
	reload: () => Promise<T>;

	adopt: (latest: T) => string | undefined;

	notify: (message: string) => void;

	notice: string;

	reloadFailed?: string;
}

export function useVersionConflict<T>(
	options: Options<T>,
): (notice?: string) => Promise<boolean> {
	const errorRefText = useErrorRefText();
	const latest = React.useRef({ options, errorRefText });
	latest.current = { options, errorRefText };
	return React.useCallback(async (notice?: string) => {
		const { options, errorRefText } = latest.current;
		const { reload, adopt, notify, notice: defaultNotice } = options;
		let fresh: T;
		try {
			fresh = await reload();
		} catch {
			notify(
				options.reloadFailed ??
					errorRefText(errorRef("common.versionReloadFailed")),
			);
			return false;
		}
		notify(adopt(fresh) ?? notice ?? defaultNotice);
		return true;
	}, []);
}

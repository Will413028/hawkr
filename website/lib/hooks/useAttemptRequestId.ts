"use client";

import * as React from "react";
import { newRequestId } from "@/lib/chat/request-id";

export function useAttemptRequestId() {
	const attempt = React.useRef<{ key: string; requestId: string } | null>(null);
	const requestIdFor = React.useCallback((content: unknown): string => {
		const key = JSON.stringify(content);
		if (attempt.current?.key !== key) {
			attempt.current = { key, requestId: newRequestId() };
		}
		return attempt.current.requestId;
	}, []);
	const reset = React.useCallback(() => {
		attempt.current = null;
	}, []);
	return { requestIdFor, reset };
}

"use client";

import {
	type RequestIdSlot,
	requestIdFor,
} from "@hawkr/api/connect/request-id";
import * as React from "react";
import { newRequestId } from "@/lib/chat/request-id";

export function useAttemptRequestId() {
	const attempt = React.useRef<RequestIdSlot | null>(null);
	const attemptIdFor = React.useCallback((content: unknown): string => {
		attempt.current = requestIdFor(
			attempt.current,
			JSON.stringify(content),
			newRequestId,
		);
		return attempt.current.id;
	}, []);
	const reset = React.useCallback(() => {
		attempt.current = null;
	}, []);
	return { requestIdFor: attemptIdFor, reset };
}

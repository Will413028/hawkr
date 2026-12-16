"use client";

import type { NotificationAudience } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import * as React from "react";
import { fetchUnreadCount } from "@/lib/notifications/inbox";

export interface UnreadCountState {
	count: number;
	loading: boolean;

	baselineReady: boolean;
	refresh: () => Promise<void>;
	setCount: (next: number) => void;
	decrement: (by?: number) => void;
	increment: (by?: number) => void;
}

interface UseUnreadCountOptions {
	enabled: boolean;

	audience: NotificationAudience;

	resetSignal?: unknown;
}

export function useUnreadCount({
	enabled,
	audience,
	resetSignal,
}: UseUnreadCountOptions): UnreadCountState {
	const [count, setCountState] = React.useState(0);
	const [loading, setLoading] = React.useState(false);
	const [settledSignal, setSettledSignal] = React.useState<unknown>(null);
	const resetSignalRef = React.useRef(resetSignal);
	resetSignalRef.current = resetSignal;
	const generationRef = React.useRef(0);
	const settle = React.useCallback(() => {
		setLoading(false);
		setSettledSignal(resetSignalRef.current);
	}, []);

	const load = React.useCallback(async () => {
		const generation = ++generationRef.current;
		if (!enabled) {
			setCountState(0);
			setLoading(false);
			setSettledSignal(null);
			return;
		}
		setLoading(true);
		try {
			const next = await fetchUnreadCount(audience);
			if (generation === generationRef.current) setCountState(next);
		} catch {
		} finally {
			if (generation === generationRef.current) settle();
		}
	}, [audience, enabled, settle]);

	React.useEffect(() => {
		void resetSignal;
		setCountState(0);
		setSettledSignal(null);
		void load();
		return () => {
			generationRef.current += 1;
		};
	}, [load, resetSignal]);

	const setCount = React.useCallback(
		(next: number) => {
			generationRef.current += 1;
			settle();
			setCountState(Math.max(0, next));
		},
		[settle],
	);

	const decrement = React.useCallback(
		(by = 1) => {
			generationRef.current += 1;
			settle();
			setCountState((prev) => Math.max(0, prev - by));
		},
		[settle],
	);

	const increment = React.useCallback(
		(by = 1) => {
			generationRef.current += 1;
			settle();
			setCountState((prev) => prev + by);
		},
		[settle],
	);

	return React.useMemo<UnreadCountState>(
		() => ({
			count,
			loading,
			baselineReady: settledSignal === resetSignal,
			refresh: load,
			setCount,
			decrement,
			increment,
		}),
		[
			count,
			loading,
			settledSignal,
			resetSignal,
			load,
			setCount,
			decrement,
			increment,
		],
	);
}

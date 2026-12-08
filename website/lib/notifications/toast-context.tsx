"use client";

import * as React from "react";
import {
	NotificationToastViewport,
	type ToastView,
} from "@/components/shared/NotificationToast";

export type ToastInput = Omit<ToastView, "id">;

interface ToastApi {
	show: (toast: ToastInput) => void;
	dismiss: (id: number) => void;
}

const ToastContext = React.createContext<ToastApi | null>(null);
const MAX_TOTAL = 12;

export function NotificationToastProvider({
	children,
}: {
	children: React.ReactNode;
}) {
	const [toasts, setToasts] = React.useState<ToastView[]>([]);
	const idRef = React.useRef(0);
	const activeKeys = React.useRef<Set<string>>(new Set());

	const dismiss = React.useCallback((id: number) => {
		setToasts((prev) => {
			const gone = prev.find((t) => t.id === id);
			if (gone?.dedupeKey) activeKeys.current.delete(gone.dedupeKey);
			return prev.filter((t) => t.id !== id);
		});
	}, []);

	const show = React.useCallback((toast: ToastInput) => {
		idRef.current += 1;
		const next: ToastView = { ...toast, id: idRef.current };
		const replacing =
			!!toast.dedupeKey && activeKeys.current.has(toast.dedupeKey);
		if (toast.dedupeKey) activeKeys.current.add(toast.dedupeKey);
		setToasts((prev) => {
			if (replacing) {
				const at = prev.findIndex((t) => t.dedupeKey === toast.dedupeKey);
				if (at >= 0) return prev.map((t, i) => (i === at ? next : t));
			}
			const merged = [...prev, next];
			if (merged.length <= MAX_TOTAL) return merged;
			for (const dropped of merged.slice(0, merged.length - MAX_TOTAL)) {
				if (dropped.dedupeKey) activeKeys.current.delete(dropped.dedupeKey);
			}
			return merged.slice(-MAX_TOTAL);
		});
	}, []);

	const api = React.useMemo<ToastApi>(
		() => ({ show, dismiss }),
		[show, dismiss],
	);

	return (
		<ToastContext.Provider value={api}>
			{children}
			<NotificationToastViewport toasts={toasts} onDismiss={dismiss} />
		</ToastContext.Provider>
	);
}

export function useNotificationToast(): ToastApi {
	const ctx = React.useContext(ToastContext);
	if (ctx) return ctx;
	return { show: () => {}, dismiss: () => {} };
}

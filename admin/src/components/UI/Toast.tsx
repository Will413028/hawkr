"use client";

import {
	createContext,
	type ReactNode,
	useCallback,
	useContext,
	useEffect,
	useMemo,
	useRef,
	useState,
	useSyncExternalStore,
} from "react";
import { createPortal } from "react-dom";
import {
	getTopModalOverlay,
	MODAL_EXEMPT_ATTRIBUTE,
	subscribeModalStack,
} from "@/lib/a11y";
import "./Toast.css";
import { ToastRegions } from "./ToastRegions";

export type ToastTone = "success" | "warning" | "error";

const TOAST_MS = 3000;

interface ToastApi {
	showToast: (message: string, tone?: ToastTone) => void;
}

const ToastContext = createContext<ToastApi | null>(null);

export function useToast(): ToastApi {
	const api = useContext(ToastContext);
	if (!api) throw new Error("useToast must be used under <ToastProvider>");
	return api;
}

const regionName = (tone: ToastTone) =>
	tone === "success" ? "status" : "alert";

export function ToastProvider({ children }: { children: ReactNode }) {
	const [toast, setToast] = useState<{
		message: string;
		tone: ToastTone;
	} | null>(null);
	const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
	const [bodyHost, setBodyHost] = useState<HTMLElement | null>(null);
	const topOverlay = useSyncExternalStore(
		subscribeModalStack,
		getTopModalOverlay,
		() => null,
	);

	useEffect(() => {
		const host = document.createElement("div");
		host.setAttribute(MODAL_EXEMPT_ATTRIBUTE, "");
		document.body.appendChild(host);
		setBodyHost(host);
		return () => {
			clearTimeout(timer.current);
			host.remove();
		};
	}, []);

	const showToast = useCallback(
		(message: string, tone: ToastTone = "success") => {
			setToast({ message, tone });
			clearTimeout(timer.current);
			timer.current = setTimeout(() => setToast(null), TOAST_MS);
		},
		[],
	);
	const api = useMemo(() => ({ showToast }), [showToast]);

	let target: Element | null = null;
	if (toast) {
		const name = regionName(toast.tone);
		target =
			topOverlay?.querySelector(`[data-toast-region="${name}"]`) ??
			bodyHost?.querySelector(`[data-toast-region="${name}"]`) ??
			null;
	}

	return (
		<ToastContext.Provider value={api}>
			{children}
			{bodyHost && createPortal(<ToastRegions />, bodyHost)}
			{toast &&
				target &&
				createPortal(
					<div className={`adm-toast adm-toast--${toast.tone}`}>
						{toast.message}
					</div>,
					target,
				)}
		</ToastContext.Provider>
	);
}

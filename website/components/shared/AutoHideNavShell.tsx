"use client";

import * as React from "react";
import { useAutoHideNav } from "@/lib/hooks/useAutoHideNav";

interface NavPinContextValue {
	pin: () => () => void;
}

const NavPinContext = React.createContext<NavPinContextValue | null>(null);

export function useNavPin(): NavPinContextValue["pin"] | null {
	const ctx = React.useContext(NavPinContext);
	return ctx?.pin ?? null;
}

export default function AutoHideNavShell({
	autoHide = true,
	children,
}: {
	autoHide?: boolean;
	children: React.ReactNode;
}) {
	const { hidden, pin } = useAutoHideNav({
		disabled: !autoHide,
		topThreshold: 56,
		directionDelta: 4,
		minVisibleMs: 160,
	});
	const wrapperRef = React.useRef<HTMLDivElement>(null);

	const releaseRef = React.useRef<(() => void) | null>(null);
	const onMouseEnter = React.useCallback(() => {
		releaseRef.current?.();
		releaseRef.current = pin();
	}, [pin]);
	const onMouseLeave = React.useCallback(() => {
		releaseRef.current?.();
		releaseRef.current = null;
	}, []);
	React.useEffect(() => () => releaseRef.current?.(), []);

	const onBlurCapture = React.useCallback(
		(event: React.FocusEvent<HTMLDivElement>) => {
			const next = event.relatedTarget as Node | null;
			if (next && event.currentTarget.contains(next)) return;
			releaseRef.current?.();
			releaseRef.current = null;
		},
		[],
	);

	const ctx = React.useMemo(() => ({ pin }), [pin]);

	return (
		<NavPinContext.Provider value={ctx}>
			{/* biome-ignore lint/a11y/noStaticElementInteractions: hover-only wrapper keeps the shared navbar visible while pointer users traverse mega-menu content. */}
			<div
				ref={wrapperRef}
				data-testid="site-header"
				className="auto-nav sticky top-0 z-[200] pt-[var(--floating-nav-top-gap)] will-change-transform [transform:translate3d(0,0,0)] [--anv-hide:-120%] max-[768px]:[--anv-hide:-100%] data-[hidden=true]:[transform:translate3d(0,var(--anv-hide),0)] data-[hidden=true]:pointer-events-none [transition:transform_var(--hkui-dur-slow)_var(--hkui-ease)] max-[768px]:[transition:transform_var(--hkui-dur-base)_var(--hkui-ease)] motion-reduce:[transition:none]"
				data-hidden={hidden ? "true" : "false"}
				inert={hidden}
				onMouseEnter={onMouseEnter}
				onMouseLeave={onMouseLeave}
				onFocusCapture={onMouseEnter}
				onBlurCapture={onBlurCapture}
			>
				{children}
			</div>
			{autoHide ? (
				<div
					className="fixed inset-x-0 top-0 z-[199] h-16 bg-transparent pointer-events-none max-[768px]:h-6"
					aria-hidden="true"
				/>
			) : null}
		</NavPinContext.Provider>
	);
}

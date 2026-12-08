import {
	isProductDetailReady,
	productIdFromPathname,
} from "@/lib/loading/initial-route-ready";
import {
	navigateDocument,
	navigationIntentRecoveryDetails,
	reportNavigationWatchdogRecovery,
} from "@/lib/navigation/observability";
import {
	__resetNavigationRecoveryForTest,
	cancelNavigationRecovery,
	claimNavigationRecovery,
	navigationRecoveryTimeout,
	scheduleNavigationRecovery,
} from "@/lib/navigation/recovery-state";

export {
	MAIN_TAB_NAVIGATION_WATCHDOG_MS,
	NAVIGATION_WATCHDOG_MS,
} from "@/lib/navigation/recovery-state";

function isSamePage(target: URL): boolean {
	return (
		target.pathname === window.location.pathname &&
		target.search === window.location.search
	);
}

function normalizedPathname(pathname: string): string {
	return pathname.length > 1 ? pathname.replace(/\/+$/, "") : pathname;
}

function isCurrentTarget(target: URL): boolean {
	return (
		normalizedPathname(target.pathname) ===
			normalizedPathname(window.location.pathname) &&
		target.search === window.location.search
	);
}

function hardNavigate(targetHref: string, replace: boolean): void {
	if (!claimNavigationRecovery()) return;
	const details = navigationIntentRecoveryDetails(targetHref);
	try {
		reportNavigationWatchdogRecovery(targetHref);
	} finally {
		navigateDocument(targetHref, {
			...details,
			replace: replace || details.replace,
			reason: "watchdog_recovery",
		});
	}
}

export function armNavigationWatchdog(
	href: string,
	timeoutMs: number = navigationRecoveryTimeout(href),
): void {
	if (typeof window === "undefined") return;

	cancelNavigationRecovery();

	let target: URL;
	try {
		target = new URL(href, window.location.href);
	} catch {
		return;
	}
	if (
		target.origin !== window.location.origin ||
		!["http:", "https:"].includes(target.protocol)
	)
		return;
	if (isSamePage(target)) return;

	const startUrl = window.location.href;
	scheduleNavigationRecovery({
		timeoutMs,
		onDeadline: () => {
			const isProductTarget = productIdFromPathname(target.pathname) !== null;
			if (isProductTarget && isCurrentTarget(target)) {
				if (isProductDetailReady(target.pathname)) return;
				hardNavigate(target.href, true);
				return;
			}
			if (window.location.href !== startUrl) return;
			hardNavigate(target.href, false);
		},
	});
}

export function __resetNavigationWatchdogForTest(): void {
	__resetNavigationRecoveryForTest();
}

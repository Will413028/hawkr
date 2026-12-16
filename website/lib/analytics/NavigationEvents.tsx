"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useRef } from "react";
import { markNavigationCommitted } from "@/lib/navigation/observability";
import { track, updatePageContext } from "./gtag";
import {
	privacySafePageReferrer,
	privacySafePageTitle,
	privacySafePageViewLocation,
	shouldTrackPageView,
} from "./page-view-privacy";

export default function NavigationEvents() {
	const pathname = usePathname();
	const searchParams = useSearchParams();
	const lastPageLocationRef = useRef<string | null>(null);
	const previousPageLocationRef = useRef<string | null>(null);

	useEffect(() => {
		if (!pathname || !searchParams) return;
		const query = searchParams.toString();
		markNavigationCommitted(window.location.href);
		const { pagePath, pageLocation } = privacySafePageViewLocation({
			pathname,
			query,
			origin: window.location.origin,
		});
		if (!shouldTrackPageView(lastPageLocationRef.current, pageLocation)) return;

		const pageReferrer =
			previousPageLocationRef.current ??
			privacySafePageReferrer(document.referrer, window.location.origin);
		const pageContext = {
			page_path: pagePath,
			page_location: pageLocation,
			page_referrer: pageReferrer,
			page_title: privacySafePageTitle(document.title, pathname),
		};
		updatePageContext(pageContext);
		track("page_view", pageContext);
		lastPageLocationRef.current = pageLocation;
		previousPageLocationRef.current = pageLocation;
	}, [pathname, searchParams]);

	return null;
}

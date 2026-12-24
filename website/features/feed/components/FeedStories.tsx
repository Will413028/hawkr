"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import StoryRail, {
	type StoryItem,
	type StoryTab,
} from "@/features/feed/components/StoryRail";
import { sortNearbyStories } from "@/features/feed/nearbyStories";
import { useAuth } from "@/lib/auth/context";
import { useAppUiStore } from "@/lib/state/app-ui-store";
import { useLoginRequiredOverlay } from "@/lib/state/use-login-required-overlay";

export type StoryTabKey = "recommend" | "follow" | "nearby";

export const FEED_TABS: StoryTab[] = [
	{ key: "recommend", label: "推薦" },
	{ key: "follow", label: "追蹤中" },
	{ key: "nearby", label: "附近商家" },
];

interface FeedStoriesProps {
	items: StoryItem[];
	activeTab: StoryTabKey;
	onTabChange: (key: StoryTabKey) => void;

	previewMode?: boolean;
	hideTabsOnMobile?: boolean;

	reserveRegion?: boolean;
}

function requestBrowserLocation(): Promise<GeolocationPosition> {
	return new Promise((resolve, reject) => {
		if (!navigator.geolocation) {
			reject(new Error("GeolocationUnsupported"));
			return;
		}
		navigator.geolocation.getCurrentPosition(resolve, reject, {
			enableHighAccuracy: false,
			maximumAge: 1000 * 60 * 10,
			timeout: 8000,
		});
	});
}

export default function FeedStories({
	items,
	activeTab,
	onTabChange,
	previewMode = false,
	hideTabsOnMobile = false,
	reserveRegion = false,
}: FeedStoriesProps) {
	const te = useTranslations("errors.discovery");
	const { status, activeRole } = useAuth();
	const openSwitchToBuyer = useAppUiStore((state) => state.openSwitchToBuyer);
	const [nearbyItems, setNearbyItems] = React.useState<StoryItem[] | null>(
		null,
	);
	const [loadingNearby, setLoadingNearby] = React.useState(false);
	const [emptyMessage, setEmptyMessage] = React.useState<React.ReactNode>(null);
	const loginPayload = React.useMemo(
		() => ({
			title: "登入後即可查看個人化商家",
			description:
				"登入 Hawkr 後，可以查看追蹤中的商家，並依你的所在位置整理附近商家。",
			actionLabel: "登入 / 註冊",
		}),
		[],
	);
	const openLoginRequired = useLoginRequiredOverlay(loginPayload);

	const runAsBuyer = (action: () => void) => {
		if (status === "unknown") {
			setEmptyMessage("正在確認登入狀態...");
			return;
		}
		if (status !== "signedIn") {
			openLoginRequired();
			return;
		}
		if (activeRole !== "buyer") {
			openSwitchToBuyer(action);
			return;
		}
		action();
	};

	const loadNearby = React.useCallback(async () => {
		if (nearbyItems) return;
		setLoadingNearby(true);
		setEmptyMessage(null);
		try {
			const position = await requestBrowserLocation();
			const sorted = sortNearbyStories(items, {
				lat: position.coords.latitude,
				lng: position.coords.longitude,
			});
			setNearbyItems(sorted);
			setEmptyMessage(
				sorted.length
					? null
					: "附近商家需要定位與商家所在地資料，目前暫時沒有可排序的商家。",
			);
		} catch {
			setNearbyItems([]);
			setEmptyMessage(te("locationDenied"));
		} finally {
			setLoadingNearby(false);
		}
	}, [items, nearbyItems, te]);

	const handleTabChange = (key: string) => {
		if (previewMode) return;
		const nextKey = key as StoryTabKey;
		if (nextKey === "recommend") {
			onTabChange("recommend");
			setEmptyMessage(null);
			return;
		}
		runAsBuyer(() => {
			onTabChange(nextKey);
			if (nextKey === "follow") {
				setEmptyMessage(null);
				return;
			}
			if (nextKey === "nearby") {
				void loadNearby();
			}
		});
	};

	const visibleItems = activeTab === "nearby" ? (nearbyItems ?? items) : items;

	return (
		<StoryRail
			items={visibleItems}
			tabs={FEED_TABS}
			activeTab={activeTab}
			onTabChange={handleTabChange}
			isLoading={activeTab === "nearby" && loadingNearby}
			emptyMessage={emptyMessage}
			hideTabsOnMobile={hideTabsOnMobile}
			reserveRegion={reserveRegion}
		/>
	);
}

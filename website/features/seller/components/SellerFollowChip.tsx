"use client";

import * as React from "react";
import AuthGateWaitModal from "@/components/shared/AuthGateWaitModal";
import Button from "@/components/ui/Button";
import { useBuyerGate } from "@/lib/auth/useBuyerGate";
import { toggleFollow } from "@/lib/follow/repo";
import { useFollowAsBuyer } from "@/lib/follow/useFollowAsBuyer";
import {
	useIsFollowedSeller,
	useSetFollowedSeller,
} from "@/lib/hooks/useFollowedSellers";
import { useLoginRequiredOverlay } from "@/lib/state/use-login-required-overlay";

const CLICK_THROTTLE_MS = 350;

interface SellerFollowChipProps {
	sellerId: string | number;
	className?: string;
	label?: React.ReactNode;
	activeLabel?: React.ReactNode;
}

export default function SellerFollowChip({
	sellerId,
	className,
	label = "追蹤",
	activeLabel = "已追蹤",
}: SellerFollowChipProps) {
	const followedFlag = useIsFollowedSeller(sellerId);
	const setFollowed = useSetFollowedSeller();
	const [localActive, setLocalActive] = React.useState<boolean | null>(null);
	const [pendingAction, setPendingAction] = React.useState<
		"follow" | "unfollow" | null
	>(null);
	const loading = pendingAction !== null;
	const lastClickAtRef = React.useRef(0);
	const loginPayload = React.useMemo(
		() => ({
			title: "登入後即可追蹤商家",
			description: "追蹤後可以更快收到商家的新品、出貨與優惠動態。",
			actionLabel: "登入 / 註冊",
		}),
		[],
	);
	const openLoginRequired = useLoginRequiredOverlay(loginPayload);
	const { buyerGate, authWaiting } = useBuyerGate(openLoginRequired);
	const followAsBuyer = useFollowAsBuyer();

	const active = localActive ?? followedFlag ?? false;

	const handleClick = () => {
		const now = Date.now();
		if (now - lastClickAtRef.current < CLICK_THROTTLE_MS) return;
		lastClickAtRef.current = now;

		buyerGate((switched) => {
			if (loading) return;
			const previous = switched ? false : active;
			setPendingAction(previous ? "unfollow" : "follow");
			setLocalActive(!previous);
			setFollowed(sellerId, !previous);
			void (async () => {
				try {
					const next = switched
						? await followAsBuyer(sellerId)
						: await toggleFollow(sellerId, "seller");
					setLocalActive(next);
					setFollowed(sellerId, next);
				} catch {
					setLocalActive(previous);
					setFollowed(sellerId, previous);
				} finally {
					setPendingAction(null);
				}
			})();
		});
	};

	return (
		<>
			<Button
				type="button"
				variant="light"
				color="default"
				size="sm"
				className={`h-auto ${className ?? ""}`.trim()}
				onClick={handleClick}
				disabled={loading || authWaiting}
				isLoading={loading}
				loadingLabel={
					pendingAction === "unfollow" ? "取消追蹤商家中…" : "追蹤商家中…"
				}
				loadingReservationLabel="取消追蹤商家中…"
				aria-pressed={active}
				data-active={active ? "true" : undefined}
			>
				{active ? activeLabel : label}
			</Button>
			<AuthGateWaitModal open={authWaiting} />
		</>
	);
}

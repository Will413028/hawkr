"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import AuthGateWaitModal from "@/components/shared/AuthGateWaitModal";
import { prewarmChatDrawerThread } from "@/features/messages/components/ChatDrawerThreadLoader";
import { useAuth } from "@/lib/auth/context";
import { useAuthGate } from "@/lib/auth/useAuthGate";
import { useSellerSelf } from "@/lib/hooks/useSellerSelf";
import { isStoreMissing } from "@/lib/seller/store";
import { useAppUiStore } from "@/lib/state/app-ui-store";
import { useChatDrawerStore } from "@/lib/state/chat-drawer-store";
import { decideSellerChatAction, isOwnSellerTarget } from "./seller-chat-guard";

interface SellerChatButtonProps {
	sellerId: string;
	className?: string;

	previewMode?: boolean;

	navbarIcon?: boolean;

	onOpen?: () => void;
}

const ChatIcon = ({ size = 22 }: { size?: number }) => (
	<AppIcon name="chat" size={size} />
);

const CHAT_DRAWER_HOVER_PREWARM_MS = 140;

export default function SellerChatButton({
	sellerId,
	className,
	previewMode = false,
	navbarIcon = false,
	onOpen,
}: SellerChatButtonProps) {
	const noticeId = React.useId();
	const tError = useTranslations("errors.sellerChat");
	const [notice, setNotice] = React.useState<string | null>(null);
	const chatHref = `/account/messages/${encodeURIComponent(sellerId)}`;
	const openChat = useChatDrawerStore((state) => state.openChat);
	const openLoginRequired = useAppUiStore((state) => state.openLoginRequired);
	const openSwitchToBuyer = useAppUiStore((state) => state.openSwitchToBuyer);
	const { activeRole, hasSeller, status } = useAuth();
	const {
		data: sellerSelf,
		error: sellerSelfError,
		loading: sellerSelfLoading,
	} = useSellerSelf();
	const sellerProfileMissing = isStoreMissing(sellerSelfError);
	const sellerIdentityRef = React.useRef({
		hasSellerRole: hasSeller,
		sellerProfileMissing,
		sellerSelf,
		sellerSelfLoading,
	});
	sellerIdentityRef.current = {
		hasSellerRole: hasSeller,
		sellerProfileMissing,
		sellerSelf,
		sellerSelfLoading,
	};
	const canPrewarmChat =
		!previewMode &&
		status === "signedIn" &&
		decideSellerChatAction({
			activeRole,
			targetSellerId: sellerId,
			...sellerIdentityRef.current,
		}) === "open";
	const canPrewarmChatRef = React.useRef(canPrewarmChat);
	const hoverPrewarmTimerRef = React.useRef<number | null>(null);
	canPrewarmChatRef.current = canPrewarmChat;

	const cancelHoverPrewarm = React.useCallback(() => {
		if (hoverPrewarmTimerRef.current === null) return;
		window.clearTimeout(hoverPrewarmTimerRef.current);
		hoverPrewarmTimerRef.current = null;
	}, []);
	const prewarmIfEligible = React.useCallback(() => {
		if (canPrewarmChatRef.current) prewarmChatDrawerThread();
	}, []);
	const scheduleHoverPrewarm = React.useCallback(() => {
		cancelHoverPrewarm();
		if (!canPrewarmChatRef.current) return;

		hoverPrewarmTimerRef.current = window.setTimeout(() => {
			hoverPrewarmTimerRef.current = null;
			prewarmIfEligible();
		}, CHAT_DRAWER_HOVER_PREWARM_MS);
	}, [cancelHoverPrewarm, prewarmIfEligible]);

	React.useEffect(() => {
		if (!canPrewarmChat) cancelHoverPrewarm();
		return cancelHoverPrewarm;
	}, [canPrewarmChat, cancelHoverPrewarm]);
	const { authGate, authWaiting } = useAuthGate(() => {
		setNotice(null);
		openLoginRequired({
			redirect: chatHref,
			title: "登入後即可和商家聊天",
			description: "登入 Hawkr 後，可以直接詢問商品、配送與庫存狀態。",
			actionLabel: "登入 / 註冊",
		});
	});

	React.useEffect(() => {
		if (!notice) return;
		const timer = window.setTimeout(() => setNotice(null), 4200);
		return () => window.clearTimeout(timer);
	}, [notice]);

	const handleClick = () => {
		if (previewMode) return;
		authGate(function open({ activeRole }) {
			const decision = decideSellerChatAction({
				activeRole,
				targetSellerId: sellerId,
				...sellerIdentityRef.current,
			});

			switch (decision) {
				case "switch_role":
					openSwitchToBuyer(() => open({ activeRole: "buyer" }));
					return;
				case "own_store":
					setNotice(tError("ownStore"));
					return;
				case "checking_identity":
					setNotice(tError("checkingIdentity"));
					return;
				case "identity_unavailable":
					setNotice(tError("identityUnavailable"));
					return;
				case "open":
					prewarmChatDrawerThread();
					openChat(sellerId);
					onOpen?.();
			}
		});
	};

	if (!previewMode && hasSeller && isOwnSellerTarget(sellerId, sellerSelf)) {
		return null;
	}

	const sellerIdentityBlocked =
		hasSeller && !sellerSelf && !sellerProfileMissing;

	return (
		<div className="relative flex justify-end w-full">
			<button
				type="button"
				className={className}
				onClick={handleClick}
				onMouseEnter={scheduleHoverPrewarm}
				onMouseLeave={cancelHoverPrewarm}
				onFocus={() => {
					cancelHoverPrewarm();
					prewarmIfEligible();
				}}
				onPointerDown={(event) => {
					if (event.pointerType !== "touch") return;
					cancelHoverPrewarm();
					prewarmIfEligible();
				}}
				aria-busy={authWaiting || sellerSelfLoading}
				aria-disabled={previewMode || sellerIdentityBlocked || undefined}
				aria-describedby={notice ? noticeId : undefined}
				title={previewMode ? "買家視角預覽不會開啟聊天" : undefined}
			>
				{navbarIcon ? <AppIcon name="message" size={20} /> : <ChatIcon />}
				<span>聊天</span>
			</button>
			<AuthGateWaitModal open={authWaiting} />
			{notice ? (
				<p
					id={noticeId}
					className="absolute top-[calc(100%+10px)] right-0 z-[2] w-max max-w-[260px] m-0 py-2.5 px-3 text-hk-heading text-sm leading-[1.5] bg-hk-surface-card border border-hk-border-soft rounded-hk-sm shadow-hk-card"
					role="alert"
				>
					{notice}
				</p>
			) : null}
		</div>
	);
}

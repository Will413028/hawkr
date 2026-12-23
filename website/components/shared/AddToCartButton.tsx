"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import * as React from "react";
import AuthGateWaitModal from "@/components/shared/AuthGateWaitModal";
import { emitCartToast } from "@/components/shared/CartSnackbar";
import Button from "@/components/ui/Button";
import { trackAddToCart } from "@/lib/analytics/events";
import { useBuyerGate } from "@/lib/auth/useBuyerGate";
import { addToCart, findCartLineInCart } from "@/lib/cart";
import { flyToCart } from "@/lib/cart/flyToCart";
import { actionErrorText } from "@/lib/connect/error-text";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useLoginRequiredOverlay } from "@/lib/state/use-login-required-overlay";

interface AddToCartButtonProps {
	skuId: string;
	quantity?: number;
	className?: string;
	children?: React.ReactNode;
	addedLabel?: React.ReactNode;
	stopPropagation?: boolean;
	ariaLabel?: string;
	disabled?: boolean;
	onAdded?: () => void;
}

const PENDING_VISIBLE_AFTER_MS = 260;

export default function AddToCartButton({
	skuId,
	quantity = 1,
	className,
	children = "加入購物車",
	addedLabel = "已加入",
	stopPropagation = false,
	ariaLabel,
	disabled = false,
	onAdded,
}: AddToCartButtonProps) {
	const errorDefaults = useDefaultErrorText();
	const [added, setAdded] = React.useState(false);
	const [pending, setPending] = React.useState(false);

	const [showPending, setShowPending] = React.useState(false);
	const buttonRef = React.useRef<HTMLButtonElement & HTMLAnchorElement>(null);
	const pendingTimerRef = React.useRef<number | null>(null);
	const addedTimerRef = React.useRef<number | null>(null);
	const hadFocusRef = React.useRef(false);

	React.useEffect(() => {
		if (showPending || !hadFocusRef.current) return;
		hadFocusRef.current = false;
		const active = document.activeElement;
		if (active && active !== document.body) return;
		buttonRef.current?.focus({ preventScroll: true });
	}, [showPending]);

	React.useEffect(
		() => () => {
			if (pendingTimerRef.current != null)
				window.clearTimeout(pendingTimerRef.current);
			if (addedTimerRef.current != null)
				window.clearTimeout(addedTimerRef.current);
		},
		[],
	);

	const loginPayload = React.useMemo(
		() => ({
			title: "登入後即可加入購物車",
			description: "登入 Hawkr 即可下單、追蹤訂單，並把購物車跨裝置同步。",
			actionLabel: "登入 / 註冊",
		}),
		[],
	);
	const openLoginRequired = useLoginRequiredOverlay(loginPayload);
	const { buyerGate, authWaiting } = useBuyerGate(openLoginRequired);

	const onClick = (event: React.MouseEvent<HTMLButtonElement>) => {
		if (stopPropagation) event.stopPropagation();
		if (disabled || pending || authWaiting) return;
		hadFocusRef.current =
			typeof document !== "undefined" &&
			document.activeElement === buttonRef.current;
		buyerGate(() => void performAdd());
	};

	const performAdd = async () => {
		setPending(true);
		pendingTimerRef.current = window.setTimeout(() => {
			setShowPending(true);
			pendingTimerRef.current = null;
		}, PENDING_VISIBLE_AFTER_MS);
		try {
			const cart = await addToCart(skuId, quantity);
			const addedQuantity = Math.max(1, Number(quantity || 1));
			const found = findCartLineInCart(cart, skuId);
			if (found) {
				trackAddToCart(found.line, found.group.store?.name, addedQuantity);
			}
			setAdded(true);
			flyToCart(buttonRef.current, addedQuantity);
			emitCartToast(
				found ? { message: `已加入購物車：${found.line.title}` } : {},
			);
			onAdded?.();
			if (addedTimerRef.current != null)
				window.clearTimeout(addedTimerRef.current);
			addedTimerRef.current = window.setTimeout(() => {
				setAdded(false);
				addedTimerRef.current = null;
			}, 1400);
		} catch (err) {
			if (err instanceof ConnectError && err.code === Code.Unauthenticated) {
				openLoginRequired();
			} else {
				emitCartToast({
					message: actionErrorText(err, errorDefaults),
					tone: "error",
				});
			}
		} finally {
			if (pendingTimerRef.current != null) {
				window.clearTimeout(pendingTimerRef.current);
				pendingTimerRef.current = null;
			}
			setPending(false);
			setShowPending(false);
		}
	};

	return (
		<>
			<Button
				ref={buttonRef}
				type="button"
				className={`transition-colors motion-reduce:transition-none data-[added=true]:bg-[var(--hkui-secondary)] ${className ?? ""}`.trim()}
				onClick={onClick}
				aria-disabled={showPending || authWaiting || undefined}
				disabled={disabled}
				isLoading={showPending}
				loadingLabel="加入中…"
				aria-label={ariaLabel || undefined}
				aria-busy={pending || authWaiting || undefined}
				data-added={added ? "true" : "false"}
				data-pending={showPending ? "true" : "false"}
			>
				{added ? addedLabel : children}
			</Button>
			<AuthGateWaitModal open={authWaiting} />
		</>
	);
}

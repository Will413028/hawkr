"use client";

import * as React from "react";
import { AddressPickerSheet } from "@/components/shared/AddressPickerSheet";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import { emitCartToast } from "@/components/shared/CartSnackbar";
import Link from "@/components/shared/Link";
import ZoneUnavailable from "@/components/shared/ZoneUnavailable";
import Button from "@/components/ui/Button";
import {
	cartSellerKeyOf,
	cartStoreIdForGroup,
	reconcileCartSelection,
	selectCartItem,
	selectCartSeller,
} from "@/features/cart/cartSelection";
import { useCartUiStore } from "@/features/cart/cartUiStore";
import { AddressTargetRow } from "@/features/cart/components/AddressTargetRow";
import {
	CartRowOperationContext,
	type CartRowPendingAction,
} from "@/features/cart/components/CartProductTile";
import { CouponSelectionSheet } from "@/features/cart/components/CouponSelectionSheet";
import { SellerGroupCard } from "@/features/cart/components/SellerGroupCard";
import { ShippingBasisLine } from "@/features/cart/components/ShippingBasisLine";
import { addressText } from "@/lib/addresses/repo";
import { trackRemoveFromCart, trackViewCart } from "@/lib/analytics/events";
import { useAuth } from "@/lib/auth/context";
import type { CartLine } from "@/lib/cart";
import {
	getSavedItems,
	removeSavedItem,
	type SavedCartItem,
	saveItem,
} from "@/lib/cart/saved";
import { resolveDeliveryTemp } from "@/lib/checkout/delivery-temp";
import { writeCheckoutDraft } from "@/lib/checkout/draft";
import { checkoutValidationBlock } from "@/lib/checkout/validation-block";
import { getCartCouponAvailability } from "@/lib/coupons/availability";
import type { CartAvailableCoupon } from "@/lib/coupons/repo";
import { useAddresses } from "@/lib/hooks/useAddresses";
import { useCart } from "@/lib/hooks/useCart";
import { useCartCoupons } from "@/lib/hooks/useCartCoupons";
import { useCheckoutValidation } from "@/lib/hooks/useCheckoutValidation";
import { imageUri } from "@/lib/media/image";
import {
	minorUnits,
	minorUnitsOrUndefined,
	minorUnitsOrZero,
} from "@/lib/money/minor-units";
import { CartPageHeader } from "./components/CartPageHeader";

export function clampCartQuantity(
	quantity: number,
	maxQuantity: number,
): number {
	return Math.max(0, Math.min(maxQuantity, Math.floor(quantity)));
}

const STALE_VALIDATE_MS = 60_000;
const ADDRESS_PROMPT = "請選擇收件地址";
const VALIDATION_FAILED = "物流驗證失敗";
const CHECKOUT_NOT_SYNCED = "結帳資料尚未同步完成，請再試一次";
const CART_TOTAL_LOADING = "計算中…";

function ntFormat(n: number | bigint) {
	const value =
		typeof n === "bigint"
			? n < BigInt(0)
				? BigInt(0)
				: n
			: Math.max(0, Math.round(n));
	return `NT$ ${new Intl.NumberFormat("zh-TW").format(value)}`;
}

function readStringField(value: unknown, keys: string[]) {
	const record =
		value && typeof value === "object"
			? (value as Record<string, unknown>)
			: {};
	for (const key of keys) {
		const next = record[key];
		if (next != null && String(next) !== "") return String(next);
	}
	return "";
}

function sameSelection(
	a: Record<string, boolean>,
	b: Record<string, boolean>,
): boolean {
	const aKeys = Object.keys(a);
	const bKeys = Object.keys(b);
	if (aKeys.length !== bKeys.length) return false;
	for (const key of aKeys) {
		if (a[key] !== b[key]) return false;
	}
	return true;
}

export default function CartClient() {
	const { status: authStatus } = useAuth();
	const signedIn = authStatus === "signedIn";
	const [mounted, setMounted] = React.useState(false);
	const [saved, setSaved] = React.useState<SavedCartItem[]>([]);

	React.useEffect(() => {
		let active = true;
		const hydrateBrowserState = async () => {
			try {
				await useCartUiStore.persist.rehydrate();
			} catch {}
			if (!active) return;
			setSaved(getSavedItems());
			setMounted(true);
		};
		void hydrateBrowserState();
		return () => {
			active = false;
		};
	}, []);

	const addresses = useAddresses();

	const selectionInitializedRef = React.useRef(false);
	const clearCartPendingRef = React.useRef(false);
	const rowPendingRef = React.useRef(new Map<string, CartRowPendingAction>());
	const savedRestorePendingRef = React.useRef(new Set<string>());
	const [rowPendingBySku, setRowPendingBySku] = React.useState<
		Record<string, CartRowPendingAction | undefined>
	>({});
	const [savedRestorePendingById, setSavedRestorePendingById] = React.useState<
		Record<string, boolean | undefined>
	>({});
	const addressPickerOpen = useCartUiStore((state) => state.addressPickerOpen);
	const clearing = useCartUiStore((state) => state.clearing);
	const coupon = useCartUiStore((state) => state.coupon);
	const couponSheetOpen = useCartUiStore((state) => state.couponSheetOpen);
	const lastValidateAt = useCartUiStore((state) => state.lastValidateAt);
	const note = useCartUiStore((state) => state.note);
	const selected = useCartUiStore((state) => state.selected);
	const selectedAddressId = useCartUiStore((state) => state.selectedAddressId);
	const validationRefreshNonce = useCartUiStore(
		(state) => state.validationRefreshNonce,
	);
	const clearCoupon = useCartUiStore((state) => state.clearCoupon);
	const requestValidationRefresh = useCartUiStore(
		(state) => state.requestValidationRefresh,
	);
	const setAddressPickerOpen = useCartUiStore(
		(state) => state.setAddressPickerOpen,
	);
	const setClearing = useCartUiStore((state) => state.setClearing);
	const setCoupon = useCartUiStore((state) => state.setCoupon);
	const setCouponSheetOpen = useCartUiStore(
		(state) => state.setCouponSheetOpen,
	);
	const setLastValidateAt = useCartUiStore((state) => state.setLastValidateAt);
	const setNote = useCartUiStore((state) => state.setNote);
	const setSelected = useCartUiStore((state) => state.setSelected);
	const setSelectedAddressId = useCartUiStore(
		(state) => state.setSelectedAddressId,
	);
	const selectedSkuIds = React.useMemo(
		() =>
			Object.entries(selected)
				.filter(([, isSelected]) => isSelected)
				.map(([skuId]) => skuId)
				.sort(),
		[selected],
	);
	const cart = useCart(selectedSkuIds);
	const [editingQty, setEditingQty] = React.useState<Record<string, string>>(
		{},
	);
	const viewCartFiredRef = React.useRef(false);
	React.useEffect(() => {
		if (viewCartFiredRef.current) return;
		if (cart.loading || cart.items.length === 0) return;
		viewCartFiredRef.current = true;
		trackViewCart(cart.groups);
	}, [cart.loading, cart.items.length, cart.groups]);

	React.useEffect(() => {
		const onChange = () => setSaved(getSavedItems());
		window.addEventListener("storage", onChange);
		return () => {
			window.removeEventListener("storage", onChange);
		};
	}, []);

	React.useEffect(() => {
		if (!mounted || cart.loading) return;
		if (!selectionInitializedRef.current && cart.items.length === 0) return;
		const prev = useCartUiStore.getState().selected;
		const next = reconcileCartSelection(
			cart.groups,
			prev,
			!selectionInitializedRef.current,
		);
		selectionInitializedRef.current = true;
		if (!sameSelection(prev, next)) setSelected(next);
	}, [cart.groups, cart.items.length, cart.loading, mounted, setSelected]);

	const activeGroupIndex = React.useMemo(
		() =>
			cart.groups.findIndex((group) =>
				group.lines.some((line) => selected[line.skuId]),
			),
		[cart.groups, selected],
	);
	const activeGroup =
		activeGroupIndex < 0 ? null : cart.groups[activeGroupIndex];
	const activeSellerKey = React.useMemo<string | null>(() => {
		return activeGroup ? cartSellerKeyOf(activeGroup, activeGroupIndex) : null;
	}, [activeGroup, activeGroupIndex]);

	const selectedItems = React.useMemo(
		() =>
			cart.groups.flatMap((group, groupIndex) =>
				activeSellerKey !== null &&
				cartSellerKeyOf(group, groupIndex) !== activeSellerKey
					? []
					: group.lines.filter((line) => selected[line.skuId]),
			),
		[cart.groups, selected, activeSellerKey],
	);

	const selectedPurchasableItems = React.useMemo(
		() => selectedItems.filter((item) => !item.unavailability),
		[selectedItems],
	);

	const itemsSubtotal = minorUnitsOrZero(activeGroup?.selectedSubtotal);
	const couponOrderAmount = cart.selectionPreviewReady
		? itemsSubtotal
		: BigInt(0);
	const selectedCount = selectedPurchasableItems.reduce(
		(s, it) => s + it.quantity,
		0,
	);

	const checkoutItems = React.useMemo(
		() =>
			selectedPurchasableItems
				.filter((it) => it.productId != null)
				.map((it) => ({
					skuId: it.skuId,
					productId: it.productId,
					quantity: it.quantity,
				})),
		[selectedPurchasableItems],
	);
	const validation = useCheckoutValidation(
		checkoutItems,
		signedIn && checkoutItems.length > 0,
		validationRefreshNonce,
	);
	const deliveryTemp = resolveDeliveryTemp(validation.deliveryTempIntersection);
	const validationBlock = validation.loading
		? null
		: checkoutValidationBlock({
				valid: validation.valid,
				deliveryTemp,
				validationErrors: validation.validationErrors,
				fallback: VALIDATION_FAILED,
			});
	React.useEffect(() => {
		if (!validation.loading && validation.deliveryTempIntersection !== null) {
			setLastValidateAt(Date.now());
		}
	}, [
		validation.loading,
		validation.deliveryTempIntersection,
		setLastValidateAt,
	]);

	React.useEffect(() => {
		if (
			selectedAddressId != null &&
			addresses.addresses.some((a) => a.id === selectedAddressId)
		) {
			return;
		}
		if (addresses.defaultAddress) {
			setSelectedAddressId(addresses.defaultAddress.id);
		} else if (addresses.addresses.length > 0) {
			setSelectedAddressId(addresses.addresses[0].id);
		}
	}, [
		addresses.addresses,
		addresses.defaultAddress,
		selectedAddressId,
		setSelectedAddressId,
	]);

	const selectedAddress = React.useMemo(
		() => addresses.addresses.find((a) => a.id === selectedAddressId) ?? null,
		[addresses.addresses, selectedAddressId],
	);
	const reportedErrorRef = React.useRef<string>("");
	React.useEffect(() => {
		const errs = validation.validationErrors;
		if (errs.length === 0) return;
		const codes = errs.map((e) => e.errorCode);
		const sig = `${codes.join(",")}|${errs[0].errorMessage}`;
		if (reportedErrorRef.current === sig) return;
		reportedErrorRef.current = sig;
		const first = errs[0];
		const isStock = first.errorCode === "4001" || first.errorCode === "4002";
		const isOffShelf = first.errorCode === "4003";
		const isSelfPurchase = first.errorCode === "4015";
		const fallback = isStock
			? "部分商品庫存不足，請調整數量"
			: isOffShelf
				? "部分商品已下架，請重新確認購物車"
				: isSelfPurchase
					? "不可購買自己上架的商品"
					: "商品驗證失敗，請重新確認";
		emitCartToast({
			message: first.errorMessage || fallback,
			tone: "error",
			actionLabel: "查看購物車",
			actionHref: "/cart",
		});
		if (isStock || isOffShelf || isSelfPurchase) {
			void cart.refresh();
		}
	}, [validation.validationErrors, cart.refresh]);

	const reportedSuspensionRef = React.useRef(false);
	React.useEffect(() => {
		if (validation.errorCode !== 9241) {
			reportedSuspensionRef.current = false;
			return;
		}
		if (reportedSuspensionRef.current) return;
		reportedSuspensionRef.current = true;
		emitCartToast({
			message: "部分商品暫停販售，已自結帳移除",
			tone: "error",
			actionLabel: "查看購物車",
			actionHref: "/cart",
		});
		void cart.refresh();
	}, [validation.errorCode, cart.refresh]);

	const cartCoupons = useCartCoupons({
		storeId: cartStoreIdForGroup(activeGroup),
		orderAmount: couponOrderAmount,
		currency: activeGroup?.selectedSubtotal?.currencyCode || null,
		selectedCoupon: coupon,
		onUnusable: clearCoupon,
	});
	const usableCouponCount = React.useMemo(
		() =>
			cartCoupons.coupons.filter(
				(candidate) =>
					getCartCouponAvailability(candidate, {
						orderAmount: couponOrderAmount,
					}).usable,
			).length,
		[cartCoupons.coupons, couponOrderAmount],
	);

	const activeCoupon = React.useMemo(() => {
		if (!coupon) return null;
		const match = cartCoupons.coupons.find(
			(c) =>
				(c.templateId && coupon.templateId === c.templateId) ||
				(c.instanceId && coupon.instanceId === c.instanceId),
		);
		if (!match) return null;
		return getCartCouponAvailability(match, {
			orderAmount: couponOrderAmount,
		}).usable
			? match
			: null;
	}, [coupon, cartCoupons.coupons, couponOrderAmount]);

	const discount = React.useMemo(() => {
		if (!activeCoupon) return BigInt(0);
		return activeCoupon.estimatedDiscount;
	}, [activeCoupon]);

	const grandTotal =
		couponOrderAmount > discount ? couponOrderAmount - discount : BigInt(0);

	const selectionIsBusy = () =>
		clearCartPendingRef.current ||
		rowPendingRef.current.size > 0 ||
		cart.refreshing;

	const toggleGroup = (sellerKey: string, next: boolean) => {
		if (selectionIsBusy()) return;
		if (next && activeSellerKey !== sellerKey) clearCoupon();
		setSelected((prev) => selectCartSeller(cart.groups, prev, sellerKey, next));
	};

	const toggleItem = (item: CartLine, next: boolean) => {
		if (selectionIsBusy()) return;
		const groupIndex = cart.groups.findIndex((candidate) =>
			candidate.lines.some((line) => line.skuId === item.skuId),
		);
		const group = groupIndex < 0 ? undefined : cart.groups[groupIndex];
		if (next && group && activeSellerKey !== cartSellerKeyOf(group, groupIndex))
			clearCoupon();
		setSelected((prev) => selectCartItem(cart.groups, prev, item, next));
	};

	const onChangeQty = (id: string, raw: string) => {
		setEditingQty((m) => ({ ...m, [id]: raw }));
	};

	const commitQty = async (id: string) => {
		const raw = editingQty[id];
		if (raw == null) return;
		const item = cart.items.find((it) => it.skuId === id);
		const clearEditingQuantity = () =>
			setEditingQty((current) => {
				const next = { ...current };
				delete next[id];
				return next;
			});
		if (!item) {
			clearEditingQuantity();
			return;
		}
		const parsed = Math.floor(Number(raw));
		if (
			raw.trim() === "" ||
			!Number.isFinite(parsed) ||
			parsed < 1 ||
			item.maxQuantity < 1
		) {
			clearEditingQuantity();
			return;
		}
		const clamped = clampCartQuantity(parsed, item.maxQuantity);
		if (clamped !== item.quantity) await cart.updateQty(id, clamped);
		clearEditingQuantity();
	};

	const directUpdateQty = async (item: CartLine, n: number) => {
		const clamped = clampCartQuantity(n, item.maxQuantity);
		if (clamped === 0) {
			if (!window.confirm(`確定要從購物車移除「${item.title}」？`)) return;
			const group = cart.groups.find((candidate) =>
				candidate.lines.some((line) => line.skuId === item.skuId),
			);
			trackRemoveFromCart(item, group?.store?.name);
			await cart.remove(item.skuId);
			return;
		}
		await cart.updateQty(item.skuId, clamped);
	};

	const handleSaveForLater = async (item: CartLine) => {
		const outcome = await cart.remove(item.skuId);
		if (!outcome.ok) return;
		const group = cart.groups.find((candidate) =>
			candidate.lines.some((line) => line.skuId === item.skuId),
		);
		saveItem({
			id: item.skuId,
			skuId: item.skuId,
			productId: item.productId,
			name: item.title,
			price: minorUnitsOrUndefined(item.price)?.toString(),
			quantity: item.quantity,
			image: imageUri(item.image, "thumb"),
			unit: item.skuName,
			sellerName: group?.store?.name,
			sellerStoreId: group?.store?.id,
			sellerLogoUrl: imageUri(group?.store?.logo, "avatar"),
			href: item.productId ? `/products/${item.productId}` : undefined,
		});
		setSaved(getSavedItems());
	};

	const handleMoveBackToCart = async (item: SavedCartItem) => {
		if (savedRestorePendingRef.current.has(item.id)) return;
		savedRestorePendingRef.current.add(item.id);
		setSavedRestorePendingById((current) => ({
			...current,
			[item.id]: true,
		}));
		try {
			const outcome = await cart.add(item.skuId, item.quantity);
			if (outcome.ok) {
				removeSavedItem(item.id);
				setSaved(getSavedItems());
			}
		} finally {
			savedRestorePendingRef.current.delete(item.id);
			setSavedRestorePendingById((current) => {
				const next = { ...current };
				delete next[item.id];
				return next;
			});
		}
	};

	const runRowOperation = React.useCallback(
		async (
			skuId: string,
			action: CartRowPendingAction,
			operation: () => unknown,
		) => {
			if (clearCartPendingRef.current || rowPendingRef.current.has(skuId))
				return;
			rowPendingRef.current.set(skuId, action);
			setRowPendingBySku((current) => ({ ...current, [skuId]: action }));
			try {
				await operation();
			} finally {
				rowPendingRef.current.delete(skuId);
				setRowPendingBySku((current) => {
					const next = { ...current };
					delete next[skuId];
					return next;
				});
			}
		},
		[],
	);

	const hasRowPending = Object.keys(rowPendingBySku).length > 0;
	const selectionBusy = clearing || hasRowPending || cart.refreshing;
	const rowOperationCoordinator = React.useMemo(
		() => ({
			pendingBySku: rowPendingBySku,
			blocked: clearing,
			selectionBlocked: selectionBusy,
			run: runRowOperation,
		}),
		[clearing, rowPendingBySku, runRowOperation, selectionBusy],
	);

	const handleClearCart = async () => {
		if (
			clearCartPendingRef.current ||
			rowPendingRef.current.size > 0 ||
			savedRestorePendingRef.current.size > 0 ||
			cart.items.length === 0
		)
			return;
		if (!window.confirm("確定要清空購物車？此動作無法復原。")) return;
		clearCartPendingRef.current = true;
		setClearing(true);
		try {
			const outcome = await cart.clear();
			if (outcome.ok) clearCoupon();
		} finally {
			clearCartPendingRef.current = false;
			setClearing(false);
		}
	};

	const handleApplyCoupon = (target: CartAvailableCoupon) => {
		setCoupon({
			templateId: target.templateId ?? String(target.id),
			instanceId: target.instanceId,
			title: target.title ?? target.name,
			kind: target.kind,
			storeId: target.applicableStoreId ?? "",
		});
	};

	const handleClearCoupon = () => clearCoupon();

	const checkoutHref = signedIn ? "/checkout" : "/login?redirect=/checkout";
	const addressReady = selectedAddress != null;
	const canCheckout =
		signedIn &&
		selectedPurchasableItems.length > 0 &&
		!selectionBusy &&
		deliveryTemp != null &&
		addressReady &&
		!validation.loading &&
		!validation.error &&
		validation.valid === true &&
		!selectedPurchasableItems.some((it) => !it.skuId || it.productId == null);

	const writeFrozenCheckoutDraft = React.useCallback(() => {
		if (!activeSellerKey || deliveryTemp == null || !selectedAddress) {
			return false;
		}
		const firstItem = selectedPurchasableItems[0];
		if (!firstItem) return false;
		writeCheckoutDraft({
			version: 2,
			createdAt: Date.now(),
			validateAt: lastValidateAt,
			seller: {
				key: activeSellerKey,
				name: activeGroup?.store?.name ?? "",
				logoUrl: imageUri(activeGroup?.store?.logo, "avatar"),
			},
			selectedSkuIds: selectedPurchasableItems.map((it) => it.skuId),
			deliveryTemp,
			recipient: {
				id: selectedAddress.id,
				name: readStringField(selectedAddress, [
					"receiverName",
					"receiverName",
				]),
				phone: readStringField(selectedAddress, [
					"receiverPhone",
					"receiverPhone",
				]),
				line: addressText(selectedAddress),
			},
			coupon:
				coupon && activeCoupon
					? {
							templateId: coupon.templateId,
							instanceId: coupon.instanceId,
							title: coupon.title,
							kind: String(coupon.kind ?? activeCoupon.kind ?? "discount"),
						}
					: undefined,
			note: note.trim(),
		});
		return true;
	}, [
		activeSellerKey,
		activeGroup?.store?.logo,
		activeGroup?.store?.name,
		activeCoupon,
		coupon,
		deliveryTemp,
		lastValidateAt,
		note,
		selectedAddress,
		selectedPurchasableItems,
	]);

	const handleCheckoutClick = (e: React.MouseEvent<HTMLAnchorElement>) => {
		if (!canCheckout || selectionIsBusy()) {
			e.preventDefault();
			if (selectionBusy) {
				emitCartToast({ message: "購物車更新中，請稍候再試", tone: "error" });
			} else if (selectedPurchasableItems.length === 0) {
				emitCartToast({ message: "請先選取本店可購買的商品", tone: "error" });
			} else if (validation.loading) {
				emitCartToast({
					message: CHECKOUT_NOT_SYNCED,
					tone: "error",
				});
			} else if (validation.error) {
				emitCartToast({ message: validation.error, tone: "error" });
			} else if (validationBlock) {
				emitCartToast({ message: validationBlock, tone: "error" });
			} else if (
				selectedPurchasableItems.some((it) => !it.skuId || it.productId == null)
			) {
				emitCartToast({ message: "商品資料同步中，請稍後再試", tone: "error" });
			} else if (!addressReady) {
				emitCartToast({
					message: ADDRESS_PROMPT,
					tone: "error",
				});
				setAddressPickerOpen(true);
			}
			return;
		}
		const stale = Date.now() - lastValidateAt > STALE_VALIDATE_MS;
		if (stale) {
			e.preventDefault();
			emitCartToast({
				message: "正在重新驗證商品資訊，請稍候再試",
				tone: "error",
			});
			requestValidationRefresh();
			return;
		}
		if (!writeFrozenCheckoutDraft()) {
			e.preventDefault();
			emitCartToast({
				message: CHECKOUT_NOT_SYNCED,
				tone: "error",
			});
		}
	};

	if (!mounted || authStatus === "unknown") {
		return (
			<section className="flex flex-col gap-7 mb-8">
				<div
					className="flex flex-col items-center gap-3 py-[60px] px-5 text-hk-muted font-semibold"
					aria-busy="true"
				>
					<span
						className="size-8 rounded-full border-[3px] border-b-hk-primary-strong/18 border-l-hk-primary-strong/18 border-r-hk-primary-strong/18 border-t-hk-primary-strong animate-spin [animation-duration:0.9s]"
						aria-hidden="true"
					/>
					<p>正在同步購物車…</p>
				</div>
			</section>
		);
	}

	if (authStatus === "unavailable") {
		return <ZoneUnavailable required="buyer" />;
	}

	if (!signedIn) {
		return (
			<section className="flex flex-col gap-7 mb-8">
				<div className="flex flex-col gap-3 rounded-[28px] border border-hk-border-soft bg-hk-surface-card p-9 shadow-hk-card">
					<h1 className="m-0 text-hk-heading cart-type-page-title">
						登入後才能查看購物車
					</h1>
					<p className="max-w-[60ch] cart-type-body text-hk-body">
						購物車與優惠券需要登入後才會同步。登入後即可看到上次挑選的食材，並接續結帳。
					</p>
					<div className="mt-1 flex flex-wrap gap-2.5">
						<Link
							href="/login?redirect=/cart"
							hardNavigation
							className="hk-cta-primary inline-flex items-center justify-center text-base leading-6 min-h-[48px] px-[22px] rounded-[var(--radius-pill)] border border-hk-primary bg-hk-primary text-hk-inverse font-semibold no-underline transition-all duration-200 ease-in-out hover:-translate-y-0.5 hover:shadow-hk-card"
						>
							登入
						</Link>
						<Link
							href="/market/products"
							className="inline-flex items-center justify-center text-base leading-6 min-h-[48px] px-[22px] rounded-[var(--radius-pill)] border border-hk-border-soft bg-hk-surface-glass text-hk-heading font-semibold no-underline transition-all duration-200 ease-in-out hover:-translate-y-0.5 hover:shadow-hk-card"
						>
							先逛逛市集
						</Link>
					</div>
				</div>
			</section>
		);
	}

	if (cart.loading && cart.items.length === 0) {
		return (
			<section className="flex flex-col gap-7 mb-8">
				<div
					className="flex flex-col items-center gap-3 py-[60px] px-5 text-hk-muted font-semibold"
					aria-busy="true"
				>
					<span
						className="size-8 rounded-full border-[3px] border-b-hk-primary-strong/18 border-l-hk-primary-strong/18 border-r-hk-primary-strong/18 border-t-hk-primary-strong animate-spin [animation-duration:0.9s]"
						aria-hidden="true"
					/>
					<p>正在同步購物車…</p>
				</div>
			</section>
		);
	}

	if (!cart.loading && cart.items.length === 0) {
		return (
			<section className="flex flex-col gap-7 mb-8">
				<div className="flex flex-col gap-3 rounded-[28px] border border-hk-border-soft bg-hk-surface-card p-9 shadow-hk-card">
					<CartEmptyIcon />
					<h1 className="m-0 text-hk-heading cart-type-page-title">
						購物車是空的
					</h1>
					<p className="max-w-[60ch] cart-type-body text-hk-body">
						還沒有挑到喜歡的食材？從市集、食譜或當季專區開始，找到屬於這週的鮮味。
					</p>
					<div className="mt-1 flex flex-wrap gap-2.5">
						<Link
							href="/market/products"
							className="hk-cta-primary inline-flex items-center justify-center text-base leading-6 min-h-[48px] px-[22px] rounded-[var(--radius-pill)] border border-hk-primary bg-hk-primary text-hk-inverse font-semibold no-underline transition-all duration-200 ease-in-out hover:-translate-y-0.5 hover:shadow-hk-card"
						>
							前往市集
						</Link>
					</div>
				</div>

				{saved.length > 0 ? (
					<SavedForLater
						items={saved}
						onRestore={handleMoveBackToCart}
						restorePendingById={savedRestorePendingById}
						disabled={clearing || hasRowPending}
						onDelete={(id) => {
							removeSavedItem(id);
							setSaved(getSavedItems());
						}}
					/>
				) : null}
			</section>
		);
	}

	return (
		<>
			<section className="flex flex-col gap-7 mb-8">
				<CartPageHeader
					onClear={() => void handleClearCart()}
					clearing={clearing}
					disabled={
						clearing ||
						hasRowPending ||
						Object.keys(savedRestorePendingById).length > 0 ||
						cart.items.length === 0
					}
				/>
				{cart.error ? (
					<p className="hkui-login__hint hkui-login__hint--error" role="alert">
						{cart.error}
						<button
							type="button"
							className="cart-page__link-btn"
							style={{ marginLeft: 8 }}
							onClick={() => void cart.refresh()}
						>
							重試
						</button>
					</p>
				) : null}
				<div className="grid grid-cols-[minmax(0,1fr)_minmax(320px,380px)] items-start gap-6 max-[960px]:grid-cols-1">
					<div className="flex flex-col gap-5">
						<CartRowOperationContext.Provider value={rowOperationCoordinator}>
							<div className="flex flex-col gap-4">
								{signedIn ? (
									<ShippingBasisLine
										destination={cart.cart.shippingDestination}
									/>
								) : null}
								{cart.groups.map((group, groupIndex) => {
									const groupKey = cartSellerKeyOf(group, groupIndex);
									const isLocked =
										activeSellerKey != null && activeSellerKey !== groupKey;
									return (
										<SellerGroupCard
											key={groupKey}
											group={group}
											groupKey={groupKey}
											isLocked={isLocked}
											selectionBusy={selectionBusy}
											selectionPreviewReady={cart.selectionPreviewReady}
											selected={selected}
											editingQty={editingQty}
											onToggleGroup={toggleGroup}
											onToggleItem={toggleItem}
											onChangeQty={onChangeQty}
											onCommitQty={commitQty}
											onUpdateQty={directUpdateQty}
											onSelectShipping={(storeId, handle) =>
												void cart.selectShipping(storeId, handle)
											}
											onSaveForLater={handleSaveForLater}
											onRemove={async (item) => {
												if (
													window.confirm(
														`確定要從購物車移除「${item.title}」？`,
													)
												) {
													trackRemoveFromCart(item, group.store?.name);
													await cart.remove(item.skuId);
												}
											}}
										/>
									);
								})}
							</div>
						</CartRowOperationContext.Provider>

						<section className="flex flex-col gap-2 rounded-[22px] border border-hk-border-soft bg-hk-surface-card p-[18px]">
							<label
								htmlFor="cart-note"
								className="flex flex-wrap items-baseline gap-2 text-hk-heading"
							>
								<strong className="cart-type-subtitle">訂單備註</strong>
								<small className="cart-type-support text-hk-body">
									會帶到結帳頁，最多 200 字
								</small>
							</label>
							<textarea
								id="cart-note"
								value={note}
								onChange={(e) => setNote(e.target.value.slice(0, 200))}
								placeholder="例：請避開週末送達 / 樓下管理室代收"
								rows={3}
								maxLength={200}
								className="min-h-[84px] w-full resize-y rounded-hk-md border border-hk-border-soft bg-hk-surface-page px-3 py-2.5 [font:inherit] text-hk-heading focus:border-hk-primary-strong focus:shadow-[0_0_0_3px_rgb(var(--color-brand-primary-rgb)/0.16)] focus:outline-none"
							/>
							<small className="self-end cart-type-support text-hk-body">
								{note.length} / 200
							</small>
						</section>

						<SavedForLater
							items={saved}
							onRestore={handleMoveBackToCart}
							restorePendingById={savedRestorePendingById}
							disabled={clearing || hasRowPending}
							onDelete={(id) => {
								removeSavedItem(id);
								setSaved(getSavedItems());
							}}
						/>
					</div>

					<aside className="sticky top-[calc(var(--nav-height)+24px)] flex flex-col gap-4 rounded-hk-xl border border-hk-border-soft bg-hk-surface-card p-[22px] shadow-hk-card max-[960px]:static">
						<h2 className="m-0 cart-type-section-title text-hk-heading">
							訂單摘要
						</h2>
						<div className="cart-page__checkout-seller" aria-live="polite">
							{selectedItems.length > 0 ? (
								<>
									<strong className="cart-type-subtitle">
										{activeGroup?.store?.name ?? "本店"}
									</strong>
									<span className="cart-type-support">
										本次結帳 {selectedCount} 件商品
									</span>
									{selectedItems.length > selectedPurchasableItems.length ? (
										<span className="cart-type-support">
											不可購買的商品不計入結帳，可在店家區塊移除。
										</span>
									) : null}
								</>
							) : (
								<p className="m-0 cart-type-body">請先從一家店勾選商品。</p>
							)}
						</div>

						<section className="rounded-hk-lg border border-hk-border-soft bg-hk-surface-page p-3.5">
							{validation.validationErrors.length > 0 ? (
								<ul className="cart-page__shipping-errors">
									{validation.validationErrors.map((e) => (
										<li key={`${e.errorCode}-${e.errorMessage}`}>
											{e.errorMessage}
										</li>
									))}
								</ul>
							) : null}
							{validation.error ? (
								<p
									className="hkui-login__hint hkui-login__hint--error"
									role="alert"
								>
									{validation.error}
								</p>
							) : null}
							{signedIn && selectedPurchasableItems.length > 0 ? (
								<AddressTargetRow
									label="收件地址"
									line={
										selectedAddress
											? addressText(selectedAddress)
											: ADDRESS_PROMPT
									}
									missing={!selectedAddress}
									onClick={() => setAddressPickerOpen(true)}
								/>
							) : null}
						</section>

						<section className="rounded-hk-lg border border-hk-border-soft bg-hk-surface-page p-3.5">
							<h3 className="m-0 mb-2.5 cart-type-subtitle text-hk-heading">
								優惠券
							</h3>
							{!signedIn ? (
								<p className="cart-page__summary-foot">
									<Link href="/login?redirect=/cart" hardNavigation>
										登入
									</Link>{" "}
									後可使用優惠券
								</p>
							) : !activeSellerKey ? (
								<p className="cart-page__summary-foot">
									請先勾選同一賣家的商品才能套用優惠券
								</p>
							) : coupon && activeCoupon ? (
								<div className="flex flex-wrap items-center justify-between gap-2.5 rounded-hk-md border border-hk-primary-strong bg-[rgb(var(--color-brand-primary-rgb)/0.06)] px-3 py-2.5 text-hk-heading">
									<div>
										<strong className="block cart-type-subtitle">
											{coupon.title}
										</strong>
										<small className="cart-type-support text-hk-muted">
											{activeCoupon.sellerName || "全平台券"}
										</small>
									</div>
									<div className="inline-flex items-center gap-2.5">
										<b className="font-semibold text-[#c0392b]">
											{`−${ntFormat(discount)}`}
										</b>
										<button
											type="button"
											className="cart-page__link-btn"
											onClick={() => setCouponSheetOpen(true)}
										>
											更換
										</button>
										<button
											type="button"
											className="cart-page__link-btn cart-page__link-btn--danger"
											onClick={handleClearCoupon}
										>
											取消
										</button>
									</div>
								</div>
							) : cartCoupons.loading && cartCoupons.coupons.length === 0 ? (
								<p className="cart-page__summary-foot">載入優惠券中…</p>
							) : cartCoupons.coupons.length === 0 ? (
								<p className="cart-page__summary-foot">
									目前沒有可用優惠券，去{" "}
									<Link href="/account/coupons">領券中心</Link> 看看
								</p>
							) : (
								<button
									type="button"
									className="cart-page__coupon-trigger"
									onClick={() => setCouponSheetOpen(true)}
								>
									選擇優惠券（{usableCouponCount} 張可用）
								</button>
							)}
							{cartCoupons.error ? (
								<p
									className="hkui-login__hint hkui-login__hint--error"
									role="alert"
								>
									{cartCoupons.error}
								</p>
							) : null}
						</section>

						<dl className="m-0 flex flex-col gap-1.5 pt-1.5">
							<div className="flex items-baseline justify-between gap-3">
								<dt className="m-0 cart-type-body text-hk-body">
									商品小計（{selectedCount} 件）
								</dt>
								<dd className="m-0 cart-type-amount text-hk-heading">
									{cart.selectionPreviewReady
										? ntFormat(itemsSubtotal)
										: CART_TOTAL_LOADING}
								</dd>
							</div>
							{discount > BigInt(0) ? (
								<div className="flex items-baseline justify-between gap-3">
									<dt className="m-0 cart-type-body text-hk-body">折抵</dt>
									<dd className="m-0 cart-type-amount text-[#c0392b]">
										−{ntFormat(discount)}
									</dd>
								</div>
							) : null}
							<div className="mt-2 flex items-baseline justify-between gap-3 border-t border-dashed border-hk-border-soft pt-3">
								<dt className="m-0 cart-type-subtitle text-hk-heading">
									應付金額
								</dt>
								<dd className="m-0 cart-type-total text-hk-primary-strong">
									{!cart.selectionPreviewReady || validation.loading
										? CART_TOTAL_LOADING
										: ntFormat(grandTotal)}
								</dd>
							</div>
						</dl>

						<Link
							href={checkoutHref}
							className={`hk-cta-primary inline-flex items-center justify-center text-base leading-6 min-h-[48px] px-[22px] rounded-[var(--radius-pill)] border border-hk-primary bg-hk-primary text-hk-inverse font-semibold no-underline transition-all duration-200 ease-in-out hover:-translate-y-0.5 hover:shadow-hk-card cart-page__checkout${
								canCheckout ? "" : " cart-page__checkout--disabled"
							}`}
							aria-disabled={!canCheckout}
							onClick={handleCheckoutClick}
						>
							{signedIn
								? selectedPurchasableItems.length === 0
									? "請先選取可購買商品"
									: selectionBusy
										? "購物車更新中"
										: selectedPurchasableItems.some(
													(it) => !it.skuId || it.productId == null,
												)
											? "商品資料同步中"
											: validation.loading
												? "物流計算中"
												: validation.error || validationBlock
													? VALIDATION_FAILED
													: !addressReady
														? ADDRESS_PROMPT
														: `結帳本店商品（${selectedCount} 件）`
								: "登入後結帳"}
						</Link>

						<p className="cart-page__summary-foot">
							下單即代表你同意 <Link href="/terms">服務條款</Link> 與
							<Link href="/return-policy">退換貨政策</Link>。
						</p>
					</aside>
				</div>
			</section>

			<AddressPickerSheet
				open={addressPickerOpen}
				addresses={addresses.addresses}
				selectedId={selectedAddressId}
				loading={addresses.loading}
				returnPath="/cart"
				onSelect={(id) => setSelectedAddressId(id)}
				onClose={() => setAddressPickerOpen(false)}
			/>

			<CouponSelectionSheet
				open={couponSheetOpen}
				coupons={cartCoupons.coupons}
				selectedTemplateId={coupon?.templateId ?? null}
				orderAmount={couponOrderAmount}
				loading={cartCoupons.loading}
				error={cartCoupons.error}
				onSelect={(c) => {
					handleApplyCoupon(c);
					setCouponSheetOpen(false);
				}}
				onClear={handleClearCoupon}
				onRetry={() => void cartCoupons.refresh()}
				onClose={() => setCouponSheetOpen(false)}
			/>
		</>
	);
}

function SavedForLater({
	items,
	onRestore,
	onDelete,
	restorePendingById,
	disabled,
}: {
	items: SavedCartItem[];
	onRestore: (item: SavedCartItem) => Promise<void>;
	onDelete: (id: string) => void;
	restorePendingById: Readonly<Record<string, boolean | undefined>>;
	disabled?: boolean;
}) {
	if (items.length === 0) return null;
	return (
		<section className="flex flex-col gap-3 rounded-[22px] border border-hk-border-soft bg-hk-surface-card p-[18px]">
			<header className="flex flex-col gap-0.5">
				<h2 className="m-0 cart-type-section-title text-hk-heading">
					稍後購買 ({items.length})
				</h2>
				<small className="cart-type-support text-hk-muted">
					暫時收起來的食材，需要時可以一鍵加回購物車
				</small>
			</header>
			<ul className="m-0 flex list-none flex-col gap-2.5 p-0">
				{items.map((item) => (
					<li
						key={item.id}
						className="grid grid-cols-[64px_minmax(0,1fr)_auto] items-center gap-3 rounded-[14px] border border-hk-border-soft bg-hk-surface-page p-2.5 max-[560px]:grid-cols-[56px_minmax(0,1fr)]"
					>
						<div className="flex size-16 items-center justify-center overflow-hidden rounded-hk-md bg-hk-surface-card">
							{item.image ? (
								// eslint-disable-next-line @next/next/no-img-element
								<img
									src={item.image}
									alt={item.name}
									loading="eager"
									className="size-full object-cover"
								/>
							) : (
								<AppImage
									src=""
									alt={item.name}
									width={64}
									height={64}
									loading="eager"
									className="size-full"
								/>
							)}
						</div>
						<div className="flex min-w-0 flex-col gap-0.5">
							{item.href ? (
								<Link
									href={item.href}
									className="cart-type-subtitle text-hk-heading no-underline hover:text-hk-primary-strong"
								>
									{item.name}
								</Link>
							) : (
								<strong className="cart-type-subtitle text-hk-heading no-underline">
									{item.name}
								</strong>
							)}
							<small className="cart-type-support text-hk-muted">
								{item.unit}
								{item.sellerName ? `｜${item.sellerName}` : ""}
							</small>
							<b className="cart-type-amount text-hk-primary-strong">
								{item.price ? ntFormat(BigInt(item.price)) : "價格確認中"}
							</b>
						</div>
						<div className="inline-flex flex-col gap-1.5 max-[560px]:col-span-full max-[560px]:flex-row max-[560px]:justify-end">
							<Button
								type="button"
								variant="light"
								color="default"
								size="md"
								className="cart-page__link-btn"
								onClick={() => void onRestore(item)}
								disabled={disabled || restorePendingById[item.id]}
								isLoading={restorePendingById[item.id] === true}
								loadingLabel="加回購物車中…"
							>
								加回購物車
							</Button>
							<Button
								type="button"
								variant="light"
								color="danger"
								size="md"
								className="cart-page__link-btn cart-page__link-btn--danger"
								onClick={() => onDelete(item.id)}
								disabled={disabled || restorePendingById[item.id]}
							>
								刪除
							</Button>
						</div>
					</li>
				))}
			</ul>
		</section>
	);
}

function CartEmptyIcon() {
	return (
		<div
			className="mb-1 inline-flex size-[140px] items-center justify-center text-hk-heading"
			aria-hidden="true"
		>
			<AppIcon name="cart" size={140} />
		</div>
	);
}

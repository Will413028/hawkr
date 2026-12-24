"use client";

import { useLocale, useTranslations } from "next-intl";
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
import { startCheckoutDraft } from "@/lib/checkout/placed";
import { getCartCouponAvailability } from "@/lib/coupons/availability";
import type { CartAvailableCoupon } from "@/lib/coupons/repo";
import { useAddresses } from "@/lib/hooks/useAddresses";
import { useCart } from "@/lib/hooks/useCart";
import { useCartCoupons } from "@/lib/hooks/useCartCoupons";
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

const ADDRESS_PROMPT = "請選擇收件地址";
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
	const locale = useLocale();
	const { status: authStatus } = useAuth();
	const signedIn = authStatus === "signedIn";
	const selectionText = useTranslations("cartSelection");
	const te = useTranslations("errors.cart");
	const policyText = useTranslations("content.returnPolicy");
	const storefrontText = useTranslations("content.storefront");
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
	const selected = useCartUiStore((state) => state.selected);
	const selectedAddressId = useCartUiStore((state) => state.selectedAddressId);
	const clearCoupon = useCartUiStore((state) => state.clearCoupon);
	const setAddressPickerOpen = useCartUiStore(
		(state) => state.setAddressPickerOpen,
	);
	const setClearing = useCartUiStore((state) => state.setClearing);
	const setCoupon = useCartUiStore((state) => state.setCoupon);
	const setCouponSheetOpen = useCartUiStore(
		(state) => state.setCouponSheetOpen,
	);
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

	const selectedGroups = React.useMemo(
		() =>
			cart.groups.flatMap((group, groupIndex) => {
				const lines = group.lines.filter(
					(line) => selected[line.skuId] && !line.unavailability,
				);
				return lines.length > 0
					? [{ group, key: cartSellerKeyOf(group, groupIndex), lines }]
					: [];
			}),
		[cart.groups, selected],
	);
	const selectedItems = React.useMemo(
		() => cart.items.filter((line) => selected[line.skuId]),
		[cart.items, selected],
	);
	const selectedPurchasableItems = React.useMemo(
		() => selectedGroups.flatMap((entry) => entry.lines),
		[selectedGroups],
	);
	const storeAmountList = React.useMemo(
		() =>
			cart.selectionPreviewReady
				? selectedGroups.flatMap(({ group }) =>
						group.store?.id
							? [
									{
										storeId: group.store.id,
										orderAmount: minorUnitsOrZero(group.selectedSubtotal),
									},
								]
							: [],
					)
				: [],
		[cart.selectionPreviewReady, selectedGroups],
	);
	const storeAmounts = React.useMemo(
		() =>
			Object.fromEntries(
				storeAmountList.map((store) => [store.storeId, store.orderAmount]),
			),
		[storeAmountList],
	);
	const itemsSubtotal = selectedGroups.reduce(
		(sum, { group }) => sum + minorUnitsOrZero(group.selectedSubtotal),
		BigInt(0),
	);
	const couponOrderAmount = cart.selectionPreviewReady
		? itemsSubtotal
		: BigInt(0);
	const selectedCurrency =
		selectedGroups[0]?.group.selectedSubtotal?.currencyCode || null;
	const selectedCount = selectedPurchasableItems.reduce(
		(s, it) => s + it.quantity,
		0,
	);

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
	const cartCoupons = useCartCoupons({
		stores: storeAmountList,
		currency: selectedCurrency,
		selectedCoupon: coupon,
		onUnusable: clearCoupon,
	});
	const usableCouponCount = React.useMemo(
		() =>
			cartCoupons.coupons.filter(
				(candidate) =>
					getCartCouponAvailability(candidate, {
						orderAmount: couponOrderAmount,
						storeAmounts,
					}).usable,
			).length,
		[cartCoupons.coupons, couponOrderAmount, storeAmounts],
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
			storeAmounts,
		}).usable
			? match
			: null;
	}, [coupon, cartCoupons.coupons, couponOrderAmount, storeAmounts]);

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
		setSelected((prev) => selectCartSeller(cart.groups, prev, sellerKey, next));
	};

	const toggleItem = (item: CartLine, next: boolean) => {
		if (selectionIsBusy()) return;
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
		cart.selectionPreviewReady &&
		addressReady &&
		selectedGroups.every(({ group }) => Boolean(group.store?.id));

	const writeFrozenCheckoutDraft = () => {
		if (!selectedAddress || selectedGroups.length === 0) return;
		startCheckoutDraft({
			version: 3,
			createdAt: Date.now(),
			stores: selectedGroups.map(({ group, lines }) => ({
				storeId: group.store?.id ?? "",
				name: group.store?.name ?? "",
				logoUrl: imageUri(group.store?.logo, "avatar"),
				skuIds: lines.map((line) => line.skuId),
				shippingOptionHandle:
					group.shippingFeePreview?.selectedOptionHandle ?? "",
			})),
			recipient: {
				addressId: selectedAddress.id,
				name: selectedAddress.receiverName,
				phone: selectedAddress.receiverPhone,
				regionCode: selectedAddress.regionCode,
				postalCode: selectedAddress.postalCode,
				administrativeArea: selectedAddress.administrativeArea,
				locality: selectedAddress.locality,
				addressLines: selectedAddress.addressLines,
			},
			voucher:
				coupon && activeCoupon?.instanceId
					? { id: activeCoupon.instanceId, title: coupon.title }
					: undefined,
			notes: {},
		});
	};

	const handleCheckoutClick = (e: React.MouseEvent<HTMLAnchorElement>) => {
		if (!canCheckout || selectionIsBusy()) {
			e.preventDefault();
			if (selectionBusy) {
				emitCartToast({ message: te("updating"), tone: "error" });
			} else if (selectedPurchasableItems.length === 0) {
				emitCartToast({
					message: selectionText("selectFirst"),
					tone: "error",
				});
			} else if (!addressReady) {
				emitCartToast({
					message: ADDRESS_PROMPT,
					tone: "error",
				});
				setAddressPickerOpen(true);
			}
			return;
		}
		writeFrozenCheckoutDraft();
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
						{storefrontText("cartLoginDescription")}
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
						{storefrontText("cartEmptyDescription")}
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
									return (
										<SellerGroupCard
											key={groupKey}
											group={group}
											groupKey={groupKey}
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
										{selectionText("selected", {
											count: selectedCount,
											stores: selectedGroups.length,
										})}
									</strong>
									{selectedItems.length > selectedPurchasableItems.length ? (
										<span className="cart-type-support">
											不可購買的商品不計入結帳，可在店家區塊移除。
										</span>
									) : null}
								</>
							) : (
								<p className="m-0 cart-type-body">
									{selectionText("selectFirst")}
								</p>
							)}
						</div>

						<section className="rounded-hk-lg border border-hk-border-soft bg-hk-surface-page p-3.5">
							{signedIn && selectedPurchasableItems.length > 0 ? (
								<AddressTargetRow
									label="收件地址"
									line={
										selectedAddress
											? addressText(selectedAddress, locale)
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
							) : selectedGroups.length === 0 ? (
								<p className="cart-page__summary-foot">
									{selectionText("selectFirst")}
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
									<Link href="/account/coupons?tab=claimable">領券中心</Link>{" "}
									看看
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
									{!cart.selectionPreviewReady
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
									? te("selectFirst")
									: selectionBusy
										? "購物車更新中"
										: !addressReady
											? ADDRESS_PROMPT
											: selectionText("checkout", { count: selectedCount })
								: "登入後結帳"}
						</Link>

						<p className="cart-page__summary-foot">
							下單即代表你同意 <Link href="/terms">服務條款</Link> 與
							<Link href="/return-policy">{policyText("title")}</Link>。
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
				storeAmounts={storeAmounts}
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
	const storefrontText = useTranslations("content.storefront");
	if (items.length === 0) return null;
	return (
		<section className="flex flex-col gap-3 rounded-[22px] border border-hk-border-soft bg-hk-surface-card p-[18px]">
			<header className="flex flex-col gap-0.5">
				<h2 className="m-0 cart-type-section-title text-hk-heading">
					稍後購買 ({items.length})
				</h2>
				<small className="cart-type-support text-hk-muted">
					{storefrontText("cartLaterDescription")}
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

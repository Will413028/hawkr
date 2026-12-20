"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Avatar from "@/components/shared/Avatar";
import Button from "@/components/ui/Button";
import { Dropdown } from "@/components/ui/Dropdown";
import { selectedPurchasableLineCount } from "@/features/cart/cartSelection";
import { shippingFeeSegment } from "@/features/cart/shippingFeeSegment";
import type { CartLine, CartStoreGroup } from "@/lib/cart";
import { minorUnitsOrZero } from "@/lib/money/minor-units";
import { storeLocation } from "@/lib/seller/store-location";
import { storeCardView } from "@/lib/seller/storeCardView";
import { useStoreCardText } from "@/lib/seller/useStoreCardViews";
import { CartProductTile } from "./CartProductTile";

interface Props {
	group: CartStoreGroup;

	groupKey: string;
	isLocked: boolean;
	selected: Record<string, boolean>;
	editingQty: Record<string, string>;
	selectionBusy?: boolean;
	selectionPreviewReady?: boolean;
	onToggleGroup: (groupKey: string, next: boolean) => void;
	onToggleItem: (item: CartLine, next: boolean) => void;
	onChangeQty: (id: string, raw: string) => void;
	onCommitQty: (id: string) => void;
	onUpdateQty: (item: CartLine, next: number) => void;
	onSelectShipping?: (storeId: string, optionHandle: string) => void;
	onSaveForLater: (item: CartLine) => void;
	onRemove: (item: CartLine) => void;
}

function ntFormat(n: bigint) {
	return `NT$ ${new Intl.NumberFormat("zh-TW").format(n < BigInt(0) ? BigInt(0) : n)}`;
}

export function SellerGroupCard({
	group,
	groupKey,
	isLocked,
	selected,
	editingQty,
	selectionBusy = false,
	selectionPreviewReady = true,
	onToggleGroup,
	onToggleItem,
	onChangeQty,
	onCommitQty,
	onUpdateQty,
	onSelectShipping,
	onSaveForLater,
	onRemove,
}: Props) {
	const storeText = useStoreCardText();
	const shippingText = useTranslations("cartShippingPreview");
	const storeView = storeCardView(group.store, storeText);
	const selectionInputRef = React.useRef<HTMLInputElement | null>(null);
	const restoreSelectionFocusRef = React.useRef(false);
	React.useEffect(() => {
		if (!isLocked && restoreSelectionFocusRef.current) {
			selectionInputRef.current?.focus();
			restoreSelectionFocusRef.current = false;
		}
	}, [isLocked]);
	const groupAllSelected =
		!isLocked && group.lines.every((it) => selected[it.skuId]);
	const groupSomeSelected =
		!isLocked && group.lines.some((it) => selected[it.skuId]);
	const selectedItemCount = isLocked
		? 0
		: selectedPurchasableLineCount(group.lines, selected);
	const selectedSubtotal = isLocked
		? BigInt(0)
		: minorUnitsOrZero(group.selectedSubtotal);

	const location = storeLocation({
		regionCode: group.store?.regionCode ?? "",
		locality: group.store?.locality ?? "",
	});
	const locationText = [location?.city, location?.district]
		.filter(Boolean)
		.join("");
	const segment = shippingFeeSegment(group.shippingFeePreview);
	const shippingPreview = segment
		? segment.kind === "amount"
			? `${shippingText("fee")} ${ntFormat(segment.amount)}`
			: shippingText(segment.kind)
		: undefined;
	const shippingOptions = group.shippingFeePreview?.options ?? [];
	const storeId = group.store?.id ?? "";
	const showShippingSelector =
		selectedItemCount > 0 &&
		selectionPreviewReady &&
		storeId !== "" &&
		group.shippingFeePreview?.fee.case === "amount" &&
		shippingOptions.length > 1;
	const optionLabel = (option: (typeof shippingOptions)[number]) =>
		shippingText("optionWithFee", {
			name: option.name,
			amount: option.amount ? ntFormat(minorUnitsOrZero(option.amount)) : "",
		});
	const selectedHandle = group.shippingFeePreview?.selectedOptionHandle ?? "";
	const selectedOptionName =
		shippingOptions.find((o) => o.handle === selectedHandle)?.name ?? "";
	const sellerName =
		storeView?.name ?? group.store?.name ?? storeText.closedStore;

	return (
		<section
			aria-label={`${sellerName}購物車`}
			className="cart-page__seller-group overflow-hidden rounded-[22px] border border-hk-border-soft bg-hk-surface-card shadow-hk-card"
		>
			<header className="cart-page__seller-header">
				<div className="cart-page__seller-identity">
					<Avatar
						src={storeView?.logoUrl}
						alt=""
						entity="seller"
						className="cart-page__shop-icon"
						loading="eager"
						fallback="empty"
					/>
					<div className="cart-page__seller-name">
						<strong className="cart-type-subtitle">{sellerName}</strong>
						{storeView?.labelText ? (
							<small className="cart-page__seller-location">
								{storeView.labelText}
							</small>
						) : null}
					</div>
				</div>
				{storeView?.href ? (
					<Button
						href={storeView.href}
						variant="light"
						size="md"
						className="cart-page__shop-link"
					>
						賣家商店
					</Button>
				) : null}
				{locationText ? (
					<small className="cart-page__seller-location">
						<AppIcon name="location" size={20} />
						<span>{locationText}</span>
					</small>
				) : null}
			</header>
			<div className="cart-page__seller-controls">
				<div className="cart-page__seller-selection">
					{isLocked ? (
						<Button
							type="button"
							variant="light"
							size="md"
							className="cart-page__seller-switch"
							disabled={selectionBusy}
							onClick={() => {
								restoreSelectionFocusRef.current = true;
								onToggleGroup(groupKey, true);
							}}
						>
							改選本店商品
						</Button>
					) : (
						<label className="cart-page__seller-select">
							<input
								type="checkbox"
								className="size-[18px] accent-hk-primary-strong"
								aria-label={`選取${sellerName}的全部商品`}
								checked={groupAllSelected}
								disabled={selectionBusy}
								ref={(el) => {
									selectionInputRef.current = el;
									if (el)
										el.indeterminate = !groupAllSelected && groupSomeSelected;
								}}
								onChange={(e) => onToggleGroup(groupKey, e.target.checked)}
							/>
							<span>本店全選（{group.lines.length} 項）</span>
						</label>
					)}
					<span
						className="cart-page__seller-summary cart-type-support"
						aria-live="polite"
					>
						{selectedItemCount > 0 && selectionPreviewReady
							? `已選 ${selectedItemCount} 項・${ntFormat(selectedSubtotal)}`
							: `本店 ${group.lines.length} 項商品`}
						{selectedItemCount > 0 &&
						selectionPreviewReady &&
						shippingPreview ? (
							<span
								data-shipping-segment={segment?.kind}
								className={
									segment?.kind === "notServed"
										? "cart-page__shipping-not-served"
										: undefined
								}
							>
								{`・${shippingPreview}`}
							</span>
						) : null}
					</span>
				</div>
				{showShippingSelector ? (
					<div className="cart-page__shipping-method flex flex-col gap-1">
						{shippingOptions.length <= 3 ? (
							<div
								role="radiogroup"
								aria-label={shippingText("method")}
								className="flex flex-wrap items-center gap-x-4 gap-y-1"
							>
								<span>{shippingText("method")}</span>
								{shippingOptions.map((option) => (
									<label
										key={option.handle}
										className="flex items-center gap-2"
									>
										<input
											type="radio"
											name={`shipping-method-${groupKey}`}
											className="accent-hk-primary-strong"
											checked={option.handle === selectedHandle}
											disabled={selectionBusy}
											onChange={() =>
												onSelectShipping?.(storeId, option.handle)
											}
										/>
										<span>{optionLabel(option)}</span>
									</label>
								))}
							</div>
						) : (
							<Dropdown
								label={shippingText("method")}
								variant="bordered"
								size="sm"
								value={selectedHandle}
								disabled={selectionBusy}
								onChange={(handle) => onSelectShipping?.(storeId, handle)}
								items={shippingOptions.map((option) => ({
									value: option.handle,
									label: optionLabel(option),
								}))}
							/>
						)}
						{group.shippingFeePreview?.selectionChanged ? (
							<small role="status" className="cart-type-support">
								{shippingText("selectionChanged", { name: selectedOptionName })}
							</small>
						) : null}
					</div>
				) : null}
			</div>

			<ul className="list-none m-0 p-0 flex flex-col">
				{group.lines.map((item) => (
					<CartProductTile
						key={item.skuId}
						item={item}
						isChecked={!!selected[item.skuId]}
						isLocked={isLocked}
						editingValue={editingQty[item.skuId]}
						onCheck={(checked) => onToggleItem(item, checked)}
						onChangeQty={(raw) => onChangeQty(item.skuId, raw)}
						onCommitQty={() => onCommitQty(item.skuId)}
						onIncrement={() => onUpdateQty(item, item.quantity + 1)}
						onDecrement={() =>
							onUpdateQty(item, Math.max(0, item.quantity - 1))
						}
						onSaveForLater={() => onSaveForLater(item)}
						onRemove={() => onRemove(item)}
					/>
				))}
			</ul>
		</section>
	);
}

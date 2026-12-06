"use client";

import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Avatar from "@/components/shared/Avatar";
import Button from "@/components/ui/Button";
import type { CartItem } from "@/lib/cart";
import type { StoreCardView } from "@/lib/seller/storeCardView";
import { CartProductTile } from "./CartProductTile";

interface SellerGroup {
	sellerName: string;
	sellerStoreId: string;
	/** Canonical storefront segment (`store_code`) when the cart wire carries
	 *  one — see `sellerPath` (#365). */
	sellerStoreCode?: string;
	sellerLogoUrl?: string;
	sellerCity?: string;
	sellerDistrict?: string;
	items: CartItem[];
	subtotal: number;
}

interface Props {
	group: SellerGroup;
	/** 店家卡片（BatchGetStores）的呈現；還沒讀到或沒有卡片時是 undefined，此時不顯示進店連結。 */
	storeView?: StoreCardView;
	groupKey: string;
	isLocked: boolean;
	selected: Record<string, boolean>;
	editingQty: Record<string, string>;
	selectionBusy?: boolean;
	onToggleGroup: (groupKey: string, next: boolean) => void;
	onToggleItem: (item: CartItem, next: boolean) => void;
	onChangeQty: (id: string, raw: string) => void;
	onCommitQty: (id: string) => void;
	onUpdateQty: (item: CartItem, next: number) => void;
	onSaveForLater: (item: CartItem) => void;
	onRemove: (item: CartItem) => void;
}

function ntFormat(n: number) {
	return `NT$ ${Math.max(0, Math.round(n)).toLocaleString()}`;
}

/**
 * One seller's bucket in the cart: header (avatar + name + location +
 * selection state) → item tiles.
 */
export function SellerGroupCard({
	group,
	storeView,
	groupKey,
	isLocked,
	selected,
	editingQty,
	selectionBusy = false,
	onToggleGroup,
	onToggleItem,
	onChangeQty,
	onCommitQty,
	onUpdateQty,
	onSaveForLater,
	onRemove,
}: Props) {
	const selectionInputRef = React.useRef<HTMLInputElement | null>(null);
	const restoreSelectionFocusRef = React.useRef(false);
	React.useEffect(() => {
		if (!isLocked && restoreSelectionFocusRef.current) {
			selectionInputRef.current?.focus();
			restoreSelectionFocusRef.current = false;
		}
	}, [isLocked]);
	const groupAllSelected =
		!isLocked && group.items.every((it) => selected[it.id]);
	const groupSomeSelected =
		!isLocked && group.items.some((it) => selected[it.id]);
	const selectedItemCount = isLocked
		? 0
		: group.items.filter((it) => selected[it.id]).length;
	const selectedSubtotal = isLocked
		? 0
		: group.items
				.filter((it) => selected[it.id] && it.purchasable !== false)
				.reduce((s, it) => s + it.priceValue * it.quantity, 0);

	const locationText = [group.sellerCity, group.sellerDistrict]
		.filter(Boolean)
		.join("");

	return (
		<section
			aria-label={`${group.sellerName}購物車`}
			className="cart-page__seller-group overflow-hidden rounded-[22px] border border-hk-border-soft bg-hk-surface-card shadow-hk-card"
		>
			<header className="cart-page__seller-header">
				<div className="cart-page__seller-identity">
					<Avatar
						src={group.sellerLogoUrl}
						alt=""
						entity="seller"
						className="cart-page__shop-icon"
						loading="eager"
						fallback="empty"
					/>
					<div className="cart-page__seller-name">
						<strong className="cart-type-subtitle">
							{storeView?.name ?? group.sellerName}
						</strong>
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
								aria-label={`選取${group.sellerName}的全部商品`}
								checked={groupAllSelected}
								disabled={selectionBusy}
								ref={(el) => {
									selectionInputRef.current = el;
									if (el)
										el.indeterminate = !groupAllSelected && groupSomeSelected;
								}}
								onChange={(e) => onToggleGroup(groupKey, e.target.checked)}
							/>
							<span>本店全選（{group.items.length} 項）</span>
						</label>
					)}
					<span
						className="cart-page__seller-summary cart-type-support"
						aria-live="polite"
					>
						{selectedItemCount > 0
							? `已選 ${selectedItemCount} 項・${ntFormat(selectedSubtotal)}`
							: `本店 ${group.items.length} 項商品`}
					</span>
				</div>
			</div>

			<ul className="list-none m-0 p-0 flex flex-col">
				{group.items.map((item) => (
					<CartProductTile
						key={item.id}
						item={item}
						isChecked={!!selected[item.id]}
						isLocked={isLocked}
						editingValue={editingQty[item.id]}
						onCheck={(checked) => onToggleItem(item, checked)}
						onChangeQty={(raw) => onChangeQty(item.id, raw)}
						onCommitQty={() => onCommitQty(item.id)}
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

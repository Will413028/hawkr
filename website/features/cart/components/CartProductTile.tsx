"use client";

import { CartLineUnavailableReason } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import * as React from "react";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import type { CartLine } from "@/lib/cart";
import { imageUri } from "@/lib/media/image";
import { minorUnits } from "@/lib/money/minor-units";

interface Props {
	item: CartLine;
	isChecked: boolean;
	isLocked?: boolean;
	editingValue?: string;
	onCheck: (checked: boolean) => void;
	onChangeQty: (raw: string) => void;
	onCommitQty: () => unknown;
	onIncrement: () => unknown;
	onDecrement: () => unknown;
	onSaveForLater: () => unknown;
	onRemove: () => unknown;
}

export type CartRowPendingAction =
	| "commit-quantity"
	| "decrement"
	| "increment"
	| "save-for-later"
	| "remove";

export interface CartRowOperationCoordinator {
	pendingBySku: Readonly<Record<string, CartRowPendingAction | undefined>>;
	blocked: boolean;
	selectionBlocked?: boolean;
	run: (
		skuId: string,
		action: CartRowPendingAction,
		operation: () => unknown,
	) => Promise<void>;
}

export const CartRowOperationContext =
	React.createContext<CartRowOperationCoordinator | null>(null);

function ntFormat(n: bigint) {
	return `NT$ ${new Intl.NumberFormat("zh-TW").format(n < BigInt(0) ? BigInt(0) : n)}`;
}

export function CartProductTile({
	item,
	isChecked,
	isLocked,
	editingValue,
	onCheck,
	onChangeQty,
	onCommitQty,
	onIncrement,
	onDecrement,
	onSaveForLater,
	onRemove,
}: Props) {
	const operationCoordinator = React.useContext(CartRowOperationContext);
	const localPendingRef = React.useRef<CartRowPendingAction | null>(null);
	const [localPendingAction, setLocalPendingAction] =
		React.useState<CartRowPendingAction | null>(null);
	const pendingAction =
		operationCoordinator?.pendingBySku[item.skuId] ?? localPendingAction;
	const operationBlocked = operationCoordinator?.blocked ?? false;
	const runAction = React.useCallback(
		async (action: CartRowPendingAction, operation: () => unknown) => {
			if (operationCoordinator) {
				await operationCoordinator.run(item.skuId, action, operation);
				return;
			}
			if (localPendingRef.current) return;
			localPendingRef.current = action;
			setLocalPendingAction(action);
			try {
				await operation();
			} finally {
				localPendingRef.current = null;
				setLocalPendingAction(null);
			}
		},
		[item.skuId, operationCoordinator],
	);
	const isUnavailable = Boolean(item.unavailability);
	const unavailableMessage = item.unavailability?.message?.message;
	const stock = item.availableQuantity;
	const stockLow = stock > 0 && stock <= 5;
	const reason = item.unavailability?.reason;
	const max = item.maxQuantity;
	const quantityUnavailable =
		max < 1 ||
		(item.unavailability != null &&
			reason !== CartLineUnavailableReason.INSUFFICIENT_STOCK);
	const lineTotal =
		item.price === undefined
			? undefined
			: minorUnits(item.price) * BigInt(item.quantity);
	const onSale =
		item.price !== undefined &&
		item.compareAtPrice !== undefined &&
		minorUnits(item.compareAtPrice) > minorUnits(item.price);
	const qtyDraft = editingValue ?? String(item.quantity);
	const atMax = item.quantity >= max;
	const quantityHintId = React.useId();
	const quantityHint =
		atMax && !isUnavailable ? item.maxQuantityMessage?.message : undefined;
	const inputDisabled =
		quantityUnavailable || operationBlocked || pendingAction != null;
	const checkboxDisabled =
		isLocked ||
		operationBlocked ||
		operationCoordinator?.selectionBlocked ||
		pendingAction != null;
	const imageSrc = imageUri(item.image, "thumb") ?? "";
	const href = item.productId ? `/products/${item.productId}` : undefined;

	return (
		<li
			className={`cart-tile${isUnavailable ? " cart-tile--off" : ""}${
				isLocked ? " cart-tile--locked" : ""
			}`}
		>
			<label className="cart-tile__check">
				<input
					type="checkbox"
					checked={!isLocked && isChecked}
					disabled={checkboxDisabled}
					onChange={(e) => onCheck(e.target.checked)}
					aria-label={`選擇 ${item.title}`}
				/>
			</label>

			<div className="cart-tile__thumb">
				<AppImage
					src={imageSrc}
					alt={item.title}
					width={118}
					height={88}
					loading="eager"
					sizes="118px"
					className="size-full object-cover"
				/>
			</div>

			<div className="cart-tile__body">
				<div className="cart-tile__head">
					{href ? (
						<Link href={href} className="cart-tile__name">
							{item.title}
						</Link>
					) : (
						<strong className="cart-tile__name">{item.title}</strong>
					)}
					{unavailableMessage ? (
						<span className="cart-tile__badge">{unavailableMessage}</span>
					) : null}
					{item.skuName ? (
						<small className="cart-tile__spec">規格 : {item.skuName}</small>
					) : null}
					<small
						id={quantityHintId}
						className="cart-type-support text-hk-muted"
						role="status"
					>
						{quantityHint}
					</small>
				</div>

				<div className="cart-tile__meta">
					<div className="cart-tile__price-line">
						<small>單價</small>
						<b>
							{item.price !== undefined
								? ntFormat(minorUnits(item.price))
								: "—"}
						</b>
						{onSale && item.compareAtPrice !== undefined ? (
							<s className="cart-tile__list-price">
								{ntFormat(minorUnits(item.compareAtPrice))}
							</s>
						) : null}
					</div>
					{stock > 0 ? (
						<div className="cart-tile__stock-line">
							<small>庫存</small>
							<span
								className={
									isUnavailable
										? "cart-tile__stock cart-tile__stock--out"
										: stockLow
											? "cart-tile__stock cart-tile__stock--low"
											: "cart-tile__stock"
								}
							>
								{stock}
							</span>
						</div>
					) : null}
				</div>
			</div>

			<div className="cart-tile__qty">
				<Button
					type="button"
					variant="light"
					color="primary"
					size="md"
					radius="none"
					isIconOnly
					className="cart-tile__qty-button"
					onClick={() => void runAction("decrement", onDecrement)}
					aria-label={`減少 ${item.title} 數量`}
					disabled={inputDisabled || item.quantity <= 0}
					isLoading={pendingAction === "decrement"}
					loadingLabel={
						item.quantity <= 1
							? "移除購物車商品中…"
							: `減少 ${item.title} 數量中…`
					}
				>
					<span className="cart-tile__qty-symbol" aria-hidden="true">
						−
					</span>
				</Button>
				<input
					type="number"
					min={0}
					max={max}
					inputMode="numeric"
					value={qtyDraft}
					onChange={(e) => onChangeQty(e.target.value)}
					onBlur={() => void runAction("commit-quantity", onCommitQty)}
					onKeyDown={(e) => {
						if (e.key === "Enter") e.currentTarget.blur();
					}}
					disabled={inputDisabled}
					aria-label={`${item.title} 數量`}
					aria-describedby={quantityHintId}
					aria-busy={pendingAction === "commit-quantity" || undefined}
				/>
				<Button
					type="button"
					variant="light"
					color="primary"
					size="md"
					radius="none"
					isIconOnly
					className="cart-tile__qty-button"
					onClick={() => void runAction("increment", onIncrement)}
					aria-label={`增加 ${item.title} 數量`}
					disabled={inputDisabled || atMax}
					isLoading={pendingAction === "increment"}
					loadingLabel={`增加 ${item.title} 數量中…`}
				>
					<span className="cart-tile__qty-symbol" aria-hidden="true">
						+
					</span>
				</Button>
			</div>

			<div className="cart-tile__total">
				<strong>{lineTotal === undefined ? "—" : ntFormat(lineTotal)}</strong>
			</div>

			<div className="cart-tile__actions">
				{isUnavailable ? null : (
					<Button
						type="button"
						variant="light"
						color="default"
						size="md"
						className="cart-tile__action-btn"
						onClick={() => void runAction("save-for-later", onSaveForLater)}
						title="移至稍後購買"
						disabled={operationBlocked || pendingAction != null}
						isLoading={pendingAction === "save-for-later"}
						loadingLabel="移動中…"
					>
						稍後買
					</Button>
				)}
				<Button
					type="button"
					variant="light"
					color="danger"
					size="md"
					className="cart-tile__action-btn cart-tile__action-btn--danger"
					onClick={() => void runAction("remove", onRemove)}
					title="移除"
					disabled={operationBlocked || pendingAction != null}
					isLoading={pendingAction === "remove"}
					loadingLabel="移除中…"
				>
					移除
				</Button>
			</div>
		</li>
	);
}

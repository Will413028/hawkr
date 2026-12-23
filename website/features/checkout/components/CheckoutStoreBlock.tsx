"use client";

import type { CheckoutStorePreview } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { ShippingMethodSelector } from "@/features/cart/components/ShippingMethodSelector";
import { formatOrderMoney } from "@/features/orders/components/orderPresentation";
import type { CartLine } from "@/lib/cart";
import type { CheckoutDraftStore } from "@/lib/checkout/draft";
import { imageUri } from "@/lib/media/image";
import { ErrorNotice, ProductThumb, SellerLogo } from "./CheckoutSections";

const NOTE_MAX_RUNES = 500;

export default function CheckoutStoreBlock({
	store,
	note,
	locked,
	onNote,
	onSelectShipping,
	error,
}: {
	store: CheckoutStorePreview;
	note: string;
	locked: boolean;
	onNote: (note: string) => void;
	onSelectShipping: (handle: string) => void;
	error?: string;
}) {
	const t = useTranslations("checkout");
	const storeId = store.store?.id ?? "";
	const selected = store.shippingOptions.find(
		(option) => option.handle === store.selectedShippingOptionHandle,
	);
	const count = store.items.reduce((sum, item) => sum + item.quantity, 0);
	const noteId = `checkout-note-${storeId}`;
	return (
		<section
			aria-label={store.store?.name}
			className="flex flex-col gap-3 border-b border-dashed border-divider pb-5 mb-5 last:border-b-0 last:pb-0 last:mb-0"
		>
			<div className="flex items-center gap-3">
				<SellerLogo src={imageUri(store.store?.logo, "avatar")} />
				<strong className="text-sm font-extrabold text-foreground">
					{store.store?.name}
				</strong>
				<span className="text-xs font-bold text-foreground-soft">
					{t("storeItems", { count })}
				</span>
			</div>
			<ul className="list-none m-0 p-0 flex flex-col gap-2">
				{store.items.map((item) => (
					<li
						key={item.skuId}
						className="flex items-center gap-3 p-3 rounded-hkui-lg bg-content2 border border-divider"
					>
						<ProductThumb image={item.image} alt={item.productTitle} />
						<div className="flex-1 min-w-0 flex flex-col gap-[2px]">
							<Link
								href={`/products/${item.productId}`}
								className="text-sm font-extrabold text-foreground block truncate no-underline"
							>
								{item.productTitle}
							</Link>
							<span className="text-xs font-bold text-foreground-soft">
								{item.skuName || t("defaultSku")}{" "}
								{t("quantity", { count: item.quantity })}
							</span>
						</div>
						<b className="text-sm font-extrabold text-foreground">
							{formatOrderMoney(item.lineTotal)}
						</b>
					</li>
				))}
			</ul>
			{store.shippingOptions.length > 1 ? (
				<ShippingMethodSelector
					name={`checkout-shipping-${storeId}`}
					options={store.shippingOptions}
					selectedHandle={store.selectedShippingOptionHandle}
					disabled={locked}
					onSelect={onSelectShipping}
				/>
			) : null}
			<p className="m-0 text-xs font-bold text-foreground-soft">
				{t("handlingDays", { days: store.handlingDays })}
				{selected
					? ` · ${t("transit", {
							min: selected.transitDaysMin,
							max: selected.transitDaysMax,
						})}`
					: ""}
			</p>
			<div className="flex flex-col gap-1">
				<label
					htmlFor={noteId}
					className="text-xs font-bold text-foreground-soft"
				>
					{t("noteLabel")}
				</label>
				<textarea
					id={noteId}
					value={note}
					disabled={locked}
					rows={2}
					onChange={(event) =>
						onNote(
							Array.from(event.target.value).slice(0, NOTE_MAX_RUNES).join(""),
						)
					}
					className="w-full resize-y rounded-hk-md border border-hk-border-soft bg-hk-surface-page px-3 py-2.5 [font:inherit] text-hk-heading focus:border-hk-primary-strong focus:outline-none"
				/>
				<small className="self-end text-[0.625rem] text-foreground-soft">
					{t("noteCount", { count: Array.from(note).length })}
				</small>
			</div>
			{error ? <StoreError message={error} /> : null}
		</section>
	);
}

export function CheckoutDraftStoreBlock({
	store,
	lines,
	error,
}: {
	store: CheckoutDraftStore;
	lines: readonly CartLine[];
	error?: string;
}) {
	const t = useTranslations("checkout");
	return (
		<section
			aria-label={store.name}
			className="flex flex-col gap-3 border-b border-dashed border-divider pb-5 mb-5 last:border-b-0 last:pb-0 last:mb-0"
		>
			<div className="flex items-center gap-3">
				<SellerLogo src={store.logoUrl} />
				<strong className="text-sm font-extrabold text-foreground">
					{store.name}
				</strong>
			</div>
			<ul className="list-none m-0 p-0 flex flex-col gap-2">
				{lines.map((line) => (
					<li
						key={line.skuId}
						className="flex items-center gap-3 p-3 rounded-hkui-lg bg-content2 border border-divider"
					>
						<ProductThumb image={line.image} alt={line.title} />
						<div className="flex-1 min-w-0 flex flex-col gap-[2px]">
							<strong className="text-sm font-extrabold text-foreground block truncate">
								{line.title}
							</strong>
							<span className="text-xs font-bold text-foreground-soft">
								{line.skuName || t("defaultSku")}{" "}
								{t("quantity", { count: line.quantity })}
							</span>
						</div>
					</li>
				))}
			</ul>
			{error ? <StoreError message={error} /> : null}
		</section>
	);
}

function StoreError({ message }: { message: string }) {
	const t = useTranslations("checkout");
	return (
		<ErrorNotice message={message}>
			<Button href="/cart" variant="bordered" size="sm">
				{t("backToCart")}
			</Button>
		</ErrorNotice>
	);
}

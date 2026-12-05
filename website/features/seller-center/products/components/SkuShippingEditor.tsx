"use client";

import * as React from "react";
import { Dropdown } from "@/components/ui";
import { Input } from "@/components/ui/Input";
import {
	coerceWeightUnitCode,
	SHIPPING_METHOD_LABEL,
	ShippingFeePayer,
	ShippingMethod,
	type ShippingMethodValue,
	WEIGHT_UNIT_LABEL,
	type WeightUnitValue,
} from "@/lib/codemeta/enums";
import {
	type ProductSku,
	type SkuShippingMethod,
} from "@/lib/products/seller-repo";

interface Props {
	sku: ProductSku;
	index: number;
	onUpdate: (index: number, patch: Partial<ProductSku>) => void;
}

/** Carriers offered in the product form (mirrors the seller app: 黑貓 + 7-11). */
const CARRIERS: string[] = [
	ShippingMethod.TAQBIN,
	ShippingMethod.SEVEN_ELEVEN_STORE_PICKUP,
];
const WEIGHT_UNIT_ITEMS: ReadonlyArray<{ value: string; label: string }> = (
	Object.keys(WEIGHT_UNIT_LABEL) as WeightUnitValue[]
).map((code) => ({ value: code, label: WEIGHT_UNIT_LABEL[code] }));

function methodLabel(m: string): string {
	return SHIPPING_METHOD_LABEL[m as ShippingMethodValue] || m;
}

export default function SkuShippingEditor({ sku, index, onUpdate }: Props) {
	const selected = sku.shipping_methods ?? [];

	const unitCode = coerceWeightUnitCode(sku.unit);
	const unitLabel = WEIGHT_UNIT_LABEL[unitCode];

	const setShipping = (next: SkuShippingMethod[]) =>
		onUpdate(index, { shipping_methods: next.length ? next : undefined });

	const toggle = (type: string) => {
		if (selected.some((m) => m.type === type)) {
			setShipping(selected.filter((m) => m.type !== type));
		} else {
			setShipping([
				...selected,
				{
					type,
					fee_payer: ShippingFeePayer.BUYER,
					free_threshold: "0",
				},
			]);
		}
	};

	const patchEntry = (type: string, patch: Partial<SkuShippingMethod>) =>
		setShipping(
			selected.map((m) => (m.type === type ? { ...m, ...patch } : m)),
		);

	const cards = [
		...CARRIERS,
		...selected.map((m) => m.type).filter((t) => !CARRIERS.includes(t)),
	];

	const selectedCount = selected.length;

	const [open, setOpen] = React.useState(selectedCount > 0);

	return (
		<details
			className="group/ship border-t border-dashed border-divider pt-3"
			open={open}
			onToggle={(e) => setOpen((e.currentTarget as HTMLDetailsElement).open)}
		>
			<summary className="list-none [&::-webkit-details-marker]:hidden cursor-pointer text-sm text-foreground-muted py-1 flex items-center gap-2 select-none before:content-['▸'] before:transition-transform before:duration-150 group-open/ship:before:rotate-90">
				可配送方案
				{selectedCount > 0 ? (
					<span className="bg-hkui-primary/12 text-hkui-primary px-2 py-0.5 rounded-full text-[0.6875rem] font-bold">
						已選 {selectedCount} 個
					</span>
				) : (
					<span className="text-xs text-hk-muted font-normal">
						（黑貓 / 7-11，未設定）
					</span>
				)}
			</summary>

			<div className="mt-2 flex flex-col gap-3">
				<div className="grid grid-cols-3 gap-2 items-end">
					<DimField
						label="長 (cm)"
						value={sku.length_cm}
						onChange={(v) => onUpdate(index, { length_cm: v })}
					/>
					<DimField
						label="寬 (cm)"
						value={sku.width_cm}
						onChange={(v) => onUpdate(index, { width_cm: v })}
					/>
					<DimField
						label="高 (cm)"
						value={sku.height_cm}
						onChange={(v) => onUpdate(index, { height_cm: v })}
					/>
				</div>

				<div className="grid grid-cols-[minmax(0,2fr)_minmax(120px,1fr)] gap-2 items-end">
					<DimField
						label={`重量 (${unitLabel})`}
						value={sku.weight}
						placeholder="0"
						onChange={(v) => onUpdate(index, { weight: v })}
					/>
					<UnitField
						value={sku.unit}
						onChange={(v) => onUpdate(index, { unit: v })}
					/>
				</div>

				<ul className="list-none m-0 p-0 flex flex-col gap-2">
					{cards.map((type) => {
						const method = selected.find((m) => m.type === type);
						return (
							<ShippingOptionCard
								key={type}
								type={type}
								method={method}
								onToggle={() => toggle(type)}
								onFundingChange={(sellerPays) =>
									patchEntry(type, {
										fee_payer: sellerPays
											? ShippingFeePayer.SELLER
											: ShippingFeePayer.BUYER,
										free_threshold: sellerPays
											? method?.fee_payer === ShippingFeePayer.SELLER
												? method.free_threshold || "0"
												: "0"
											: "0",
									})
								}
								onThreshold={(v) =>
									patchEntry(type, {
										fee_payer: ShippingFeePayer.SELLER,
										free_threshold: v || "0",
									})
								}
							/>
						);
					})}
				</ul>
			</div>
		</details>
	);
}

function DimField({
	label,
	value,
	placeholder,
	onChange,
}: {
	label: string;
	value?: string;
	placeholder?: string;
	onChange: (v: string) => void;
}) {
	return (
		<Input
			variant="bordered"
			size="lg"
			type="number"
			min="0"
			label={label}
			value={value ?? ""}
			placeholder={placeholder ?? "0"}
			onChange={(e) => onChange(e.target.value)}
		/>
	);
}

function UnitField({
	value,
	onChange,
}: {
	value?: string;
	onChange: (v: string) => void;
}) {
	return (
		<Dropdown
			label="重量單位"
			variant="bordered"
			size="lg"
			value={coerceWeightUnitCode(value)}
			onChange={onChange}
			items={WEIGHT_UNIT_ITEMS}
		/>
	);
}

function ShippingOptionCard({
	type,
	method,
	onToggle,
	onFundingChange,
	onThreshold,
}: {
	type: string;
	method?: SkuShippingMethod;
	onToggle: () => void;
	onFundingChange: (sellerPays: boolean) => void;
	onThreshold: (v: string) => void;
}) {
	const isSelected = !!method;
	const sellerPays = method?.fee_payer === ShippingFeePayer.SELLER;
	const fundingName = React.useId();
	const thresholdInputId = React.useId();

	const cardTone = isSelected
		? "border-hkui-primary bg-hkui-primary/6 dark:border-hk-ink-200 dark:bg-hk-ink-200/12"
		: "border-hk-border-soft bg-hk-surface-card dark:border-[#f5dea5]/14 dark:bg-white/5";

	return (
		<li
			className={`rounded-hkui-lg border p-3 flex flex-col gap-2 transition-colors ${cardTone}`}
		>
			<label className="flex items-center gap-2.5 select-none cursor-pointer">
				<input
					type="checkbox"
					checked={isSelected}
					onChange={onToggle}
					className="w-[18px] h-[18px] accent-hkui-primary shrink-0"
				/>
				<span className="flex items-center gap-2 flex-wrap min-w-0">
					<strong className="text-sm font-bold text-foreground">
						{methodLabel(type)}
					</strong>
				</span>
			</label>

			{isSelected && (
				<div className="flex flex-col gap-2 pl-[28px] max-[768px]:pl-0">
					<fieldset className="flex flex-wrap items-center gap-x-4 gap-y-2 border-0 p-0 m-0">
						<legend className="sr-only">運費設定</legend>
						<span className="text-xs font-semibold text-foreground-muted">
							運費設定
						</span>
						<label className="flex items-center gap-1.5 cursor-pointer select-none">
							<input
								type="radio"
								name={fundingName}
								checked={!sellerPays}
								onChange={() => onFundingChange(false)}
								className="w-[16px] h-[16px] accent-hkui-primary shrink-0"
							/>
							<span className="text-xs text-foreground-muted">
								買家負擔運費
							</span>
						</label>
						<label className="flex items-center gap-1.5 cursor-pointer select-none">
							<input
								type="radio"
								name={fundingName}
								checked={sellerPays}
								onChange={() => onFundingChange(true)}
								className="w-[16px] h-[16px] accent-hkui-primary shrink-0"
							/>
							<span className="text-xs text-foreground-muted">
								賣家提供免運
							</span>
						</label>
					</fieldset>

					{sellerPays ? (
						<div className="flex flex-wrap items-center gap-x-2 gap-y-1">
							<label
								htmlFor={thresholdInputId}
								className="text-xs text-foreground-muted whitespace-nowrap"
							>
								免運門檻 NT$
							</label>
							<input
								id={thresholdInputId}
								type="number"
								min="0"
								inputMode="numeric"
								value={
									method?.free_threshold === "0" ? "" : method?.free_threshold
								}
								placeholder="留空 = 無條件免運"
								onChange={(e) => onThreshold(e.target.value)}
								className="w-44 h-8 px-2 rounded-md border border-hk-border-soft bg-hk-surface-card text-sm text-foreground focus:outline-none focus:border-hkui-primary dark:border-[#f5dea5]/16 dark:bg-white/8 dark:text-[#f8f1df] dark:placeholder:text-[#f8f1df]/45 dark:focus:border-hk-ink-200"
							/>
							<span className="text-xs text-hk-muted">
								填入金額後，買家滿額才免運。
							</span>
						</div>
					) : null}
				</div>
			)}
		</li>
	);
}

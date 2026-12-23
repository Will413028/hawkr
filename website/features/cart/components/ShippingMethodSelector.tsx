"use client";

import type { MoneyValue } from "@hawkr/api/proto/money";
import { useTranslations } from "next-intl";
import { Dropdown } from "@/components/ui/Dropdown";
import { minorUnitsOrZero } from "@/lib/money/minor-units";

export interface ShippingMethodOption {
	handle: string;
	name: string;
	amount?: MoneyValue;
}

export function ShippingMethodSelector({
	name,
	options,
	selectedHandle,
	disabled,
	onSelect,
}: {
	name: string;
	options: readonly ShippingMethodOption[];
	selectedHandle: string;
	disabled: boolean;
	onSelect: (handle: string) => void;
}) {
	const t = useTranslations("cartShippingPreview");
	const optionLabel = (option: ShippingMethodOption) =>
		t("optionWithFee", {
			name: option.name,
			amount: option.amount
				? `NT$ ${new Intl.NumberFormat("zh-TW").format(minorUnitsOrZero(option.amount))}`
				: "",
		});
	if (options.length > 3) {
		return (
			<Dropdown
				label={t("method")}
				variant="bordered"
				size="sm"
				value={selectedHandle}
				disabled={disabled}
				onChange={onSelect}
				items={options.map((option) => ({
					value: option.handle,
					label: optionLabel(option),
				}))}
			/>
		);
	}
	return (
		<div
			role="radiogroup"
			aria-label={t("method")}
			className="flex flex-wrap items-center gap-x-4 gap-y-1"
		>
			<span>{t("method")}</span>
			{options.map((option) => (
				<label key={option.handle} className="flex items-center gap-2">
					<input
						type="radio"
						name={name}
						className="accent-hk-primary-strong"
						checked={option.handle === selectedHandle}
						disabled={disabled}
						onChange={() => onSelect(option.handle)}
					/>
					<span>{optionLabel(option)}</span>
				</label>
			))}
		</div>
	);
}

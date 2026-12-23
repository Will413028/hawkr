"use client";

import { useTranslations } from "next-intl";
import {
	CHECK,
	ProductCount,
} from "@/features/market/components/CategoryFilterPopover";
import { updateUrlParams } from "@/lib/navigation/url-params";

interface OnSaleFilterProps {
	checked: boolean;
	count?: number;
}

export default function OnSaleFilter({ checked, count }: OnSaleFilterProps) {
	const t = useTranslations("market.filters");
	const disabled = count === 0 && !checked;

	return (
		<label className="market-category-popover__checkbox -mx-2 has-[input:disabled]:opacity-50 has-[input:disabled]:[&_input]:cursor-default!">
			<input
				type="checkbox"
				checked={checked}
				disabled={disabled}
				onChange={(event) =>
					updateUrlParams({
						onSale: event.currentTarget.checked ? "1" : null,
					})
				}
			/>
			<span
				className="market-category-popover__checkbox-box"
				aria-hidden="true"
			>
				{checked ? CHECK : null}
			</span>
			<span className="market-category-popover__checkbox-label">
				{t("onSaleOnly")}
			</span>
			{count === undefined ? null : <ProductCount count={count} />}
		</label>
	);
}

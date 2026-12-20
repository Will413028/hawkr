import { chosenCurrency } from "@/lib/currency-choice";

export function CurrencyField({
	label,
	available,
	picked,
	fixed,
	onPick,
	disabled,
	className,
	selectClassName,
}: {
	label: string;
	available: readonly string[];
	picked: string | undefined;
	fixed?: string;
	onPick: (currency: string) => void;
	disabled?: boolean;
	className?: string;
	selectClassName?: string;
}) {
	const value = fixed ?? chosenCurrency(available, picked);
	if (fixed !== undefined || available.length <= 1) {
		return value === undefined ? null : (
			<p className={className}>
				{label}：{value}
			</p>
		);
	}
	return (
		<label className={className}>
			{label}
			<select
				className={selectClassName}
				value={value ?? ""}
				disabled={disabled}
				onChange={(event) => onPick(event.target.value)}
			>
				<option value="" disabled>
					請選擇
				</option>
				{available.map((code) => (
					<option key={code} value={code}>
						{code}
					</option>
				))}
			</select>
		</label>
	);
}

interface MaskedValueProps {
	value: string;

	label: string;
	className?: string;
}

export function MaskedValue({ value, label, className }: MaskedValueProps) {
	const spoken = [...value].join(" ");
	return (
		<span
			role="img"
			className={["tabular-nums", className].filter(Boolean).join(" ")}
			aria-label={`${label}，${spoken}`}
		>
			{value}
		</span>
	);
}

import AppIcon from "@/components/shared/AppIcon";

export function AddressTargetRow({
	label,
	line,
	missing,
	onClick,
}: {
	label: string;
	line: string;
	missing: boolean;
	onClick: () => void;
}) {
	return (
		<div className="shipping-group__target">
			<button
				type="button"
				className={`shipping-group__target-row${missing ? " shipping-group__target-row--missing" : ""}`}
				onClick={onClick}
			>
				<AppIcon name="location" size={20} />
				<div className="shipping-group__target-text">
					<strong>{label}</strong>
					<span>{line}</span>
				</div>
				<AppIcon name="chevron-right" size={20} />
			</button>
		</div>
	);
}

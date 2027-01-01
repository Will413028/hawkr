import {
	MaterialSymbol,
	type MaterialSymbolName,
} from "@hawkr/icons/material-symbol";
import type { ReactNode } from "react";

export function Field({
	label,
	children,
	fullWidth,
}: {
	label: ReactNode;
	children: ReactNode;
	fullWidth?: boolean;
}) {
	return (
		<div className={`info-field${fullWidth ? " full-width" : ""}`}>
			<div className="field-label">{label}</div>
			<div className="field-value">{children}</div>
		</div>
	);
}

export function Section({
	id,
	icon,
	title,
	children,
}: {
	id: string;
	icon: MaterialSymbolName;
	title: string;
	children: ReactNode;
}) {
	return (
		<section className="detail-card" aria-labelledby={id}>
			<div className="section-title">
				<MaterialSymbol name={icon} />
				<h2 id={id}>{title}</h2>
			</div>
			<div className="card-body">{children}</div>
		</section>
	);
}

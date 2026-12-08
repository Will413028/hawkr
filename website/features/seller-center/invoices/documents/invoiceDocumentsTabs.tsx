"use client";

import { ScFilters, ScPill } from "@/components/shared/ScPrimitives";

export const INVOICE_DOCUMENTS_TABS = [
	{ value: "issued", label: "銷項（我開立的）" },
	{ value: "received", label: "進項（平台開給我的）" },
] as const;

export type InvoiceDocumentsTab =
	(typeof INVOICE_DOCUMENTS_TABS)[number]["value"];

export function normalizeInvoiceDocumentsTab(raw: string): InvoiceDocumentsTab {
	return raw === "received" ? "received" : "issued";
}

export function InvoiceDocumentsTabs({
	tab,
	onChange,
}: {
	tab: InvoiceDocumentsTab;
	onChange: (next: InvoiceDocumentsTab) => void;
}) {
	return (
		<ScFilters aria-label="發票方向">
			{INVOICE_DOCUMENTS_TABS.map((item) => (
				<ScPill
					key={item.value}
					as="button"
					active={tab === item.value}
					onClick={() => onChange(item.value)}
				>
					{item.label}
				</ScPill>
			))}
		</ScFilters>
	);
}

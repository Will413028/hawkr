import { Chip } from "@/components/ui";
import { INVOICE_FULFILLMENT_MODE_LABEL } from "@/lib/codemeta/generated";

interface InvoiceModeBadgeProps {
	mode: string;
	className?: string;
}

export function InvoiceModeBadge({ mode, className }: InvoiceModeBadgeProps) {
	const label = INVOICE_FULFILLMENT_MODE_LABEL[mode];
	if (!label) return null;
	return (
		<Chip variant="flat" color="default" size="sm" className={className}>
			{label}
		</Chip>
	);
}

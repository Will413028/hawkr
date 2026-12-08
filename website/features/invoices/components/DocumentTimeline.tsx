import { INVOICE_DOCUMENT_TIMELINE_EVENT_LABEL } from "@/lib/codemeta/generated";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import type { InvoiceTimelineItem } from "@/lib/invoices/types";

function eventLabel(event: string): string {
	return INVOICE_DOCUMENT_TIMELINE_EVENT_LABEL[event] ?? event;
}

interface DocumentTimelineProps {
	items: InvoiceTimelineItem[];
}

export function DocumentTimeline({ items }: DocumentTimelineProps) {
	return (
		<ol className="list-none m-0 p-0 flex flex-col gap-3">
			{items.map((item) => (
				<li
					key={`${item.occurredAt}-${item.event}`}
					className="grid grid-cols-[16px_minmax(0,1fr)] gap-3"
				>
					<span
						className="mt-1.5 size-2 rounded-full bg-hk-primary"
						aria-hidden="true"
					/>
					<div className="flex flex-col gap-0.5">
						<strong className="text-sm font-bold text-foreground">
							{eventLabel(item.event)}
						</strong>
						<time
							className="text-xs text-foreground-soft tabular-nums"
							dateTime={item.occurredAt}
						>
							{formatTaipeiDateTime(item.occurredAt) || item.occurredAt}
						</time>
						{item.note ? (
							<p className="m-0 text-xs text-foreground-soft">{item.note}</p>
						) : null}
					</div>
				</li>
			))}
		</ol>
	);
}

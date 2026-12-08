import type React from "react";

export interface InvoiceTimelineEntry {
	id: string;

	time: string;

	title: React.ReactNode;

	actor?: React.ReactNode;

	body?: React.ReactNode;
}

export default function InvoiceTimeline({
	entries,
	emptyText,
}: {
	entries: InvoiceTimelineEntry[];
	emptyText: string;
}) {
	if (entries.length === 0) {
		return <p className="invoice-timeline__empty">{emptyText}</p>;
	}
	return (
		<ol className="invoice-timeline">
			{entries.map((entry) => (
				<li key={entry.id} className="invoice-timeline__item">
					<div className="invoice-timeline__time">{entry.time}</div>
					<div className="invoice-timeline__body">
						<div className="invoice-timeline__title">{entry.title}</div>
						{entry.actor ? (
							<div className="invoice-timeline__actor">{entry.actor}</div>
						) : null}
						{entry.body ? (
							<div className="invoice-timeline__note">{entry.body}</div>
						) : null}
					</div>
				</li>
			))}
		</ol>
	);
}

"use client";

import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type MyReportItem,
	ReportTargetKind,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { moderationReportTargetKind } from "@hawkr/ui-text/keys";
import { Chip } from "@/components/ui";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";

export function formatReportTime(time: Timestamp | undefined): string {
	return time ? formatTaipeiDateTime(timestampDate(time)) : "";
}

export function ReportOutcomeChip({ text }: { text: string }) {
	return (
		<Chip size="sm" variant="flat" color="default">
			{text}
		</Chip>
	);
}

export function ReportTargetName({ item }: { item: MyReportItem }) {
	const ut = useUiText();
	if (!item.target) return null;
	const { kind } = item.target;
	const kindText = optionalText(ut, moderationReportTargetKind(kind)) ?? null;
	if (kind === ReportTargetKind.PRODUCT) {
		return (
			<>
				<span className="block">{item.productName || kindText}</span>
				{item.storeName ? (
					<span className="block">{item.storeName}</span>
				) : null}
			</>
		);
	}
	return item.storeName || kindText;
}

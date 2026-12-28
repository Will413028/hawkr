"use client";

import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import type { MyReportItem } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { commonSubjectKind } from "@hawkr/ui-text/keys";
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
	const kindText = optionalText(ut, commonSubjectKind(kind)) ?? null;
	if (kind === SubjectKind.PRODUCT) {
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

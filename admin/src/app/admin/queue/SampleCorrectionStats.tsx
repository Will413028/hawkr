"use client";

import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { useState } from "react";
import { Button } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";

const PERIOD_DAYS = 30;

export function ratioText(part: number, total: number): string {
	return total === 0 ? "-" : `${part} / ${total}`;
}

export default function SampleCorrectionStats() {
	const [period] = useState(() => {
		const end = new Date();
		const start = new Date(end.getTime() - PERIOD_DAYS * 24 * 60 * 60 * 1000);
		return {
			startTime: timestampFromDate(start),
			endTime: timestampFromDate(end),
		};
	});
	const stats = useQuery(
		ModerationAdminService.method.getSampleCorrectionStats,
		period,
	);

	if (stats.isError) {
		return (
			<p role="alert">
				{connectErrorText(stats.error, "判錯比例讀取失敗")}
				<Button variant="outline" onClick={() => void stats.refetch()}>
					重試
				</Button>
			</p>
		);
	}
	const data = stats.data;
	if (!data) return null;
	return (
		<p className="page-subtitle">
			{`近 ${PERIOD_DAYS} 天：解除的內容比對處置中樣本錯了 ${ratioText(data.wrongSampleCount, data.liftedContentMatchCount)}・選圖的內容中沒有違規圖片 ${ratioText(data.noViolatingImageCount, data.imageChoiceCount)}`}
		</p>
	);
}

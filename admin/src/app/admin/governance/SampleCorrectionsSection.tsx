"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { SampleCorrection } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	adminModerationCorrectionEntry,
	adminModerationLiftReason,
} from "@hawkr/ui-text/keys";
import { useState } from "react";
import { AdminReference } from "@/components/reference/Reference";
import { Button, useToast } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { Section } from "./DetailBits";

export const REACTIVATE_LABEL = "重新啟用樣本";
export const WITHDRAW_LABEL = "撤回判定";

interface Props {
	corrections: readonly SampleCorrection[];
	onReactivate: (correctionId: string) => Promise<unknown>;
}

export default function SampleCorrectionsSection({
	corrections,
	onReactivate,
}: Props) {
	const [pending, setPending] = useState<string | null>(null);
	const { showToast } = useToast();
	if (corrections.length === 0) return null;

	const reactivate = async ({
		id,
		reactivatableSampleCount,
	}: SampleCorrection) => {
		setPending(id);
		try {
			await onReactivate(id);
			showToast(
				reactivatableSampleCount > 0 ? "已重新啟用樣本" : "已撤回判定",
				"success",
			);
		} catch (caught) {
			showToast(
				connectErrorText(
					caught,
					"操作失敗，沒有任何變動；請確認網路狀態後再試一次。",
				),
				"error",
			);
		} finally {
			setPending(null);
		}
	};

	return (
		<Section id="sample-corrections-title" icon="history" title="判錯紀錄">
			<ul>
				{corrections.map((correction) => (
					<li key={correction.id}>
						<p>
							{[
								correction.createTime
									? formatDateTimeShort(timestampDate(correction.createTime))
									: "-",
								staffTextOrUnknown(
									adminModerationCorrectionEntry(correction.entry),
								),
								staffTextOrUnknown(
									adminModerationLiftReason(correction.reason),
								),
								`停用樣本 ${correction.disabledSampleCount} 筆`,
							].join("・")}
							・管理員 <AdminReference id={correction.createdByAdminId} />
						</p>
						{correction.reactivateTime && (
							<p>
								{`${formatDateTimeShort(timestampDate(correction.reactivateTime))} 由管理員 `}
								<AdminReference id={correction.reactivatedByAdminId} />
								{" 重新啟用"}
							</p>
						)}
						{correction.canReactivate && (
							<Button
								variant="outline"
								disabled={pending !== null}
								onClick={() => void reactivate(correction)}
							>
								{correction.reactivatableSampleCount > 0
									? REACTIVATE_LABEL
									: WITHDRAW_LABEL}
							</Button>
						)}
					</li>
				))}
			</ul>
		</Section>
	);
}

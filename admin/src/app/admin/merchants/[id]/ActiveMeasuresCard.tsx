"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery as useConnectQuery } from "@connectrpc/connect-query";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";

import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Link from "next/link";
import { MeasureActorName } from "@/components/reference/MeasureActor";
import { Button } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { unavailableLabels } from "@/lib/unavailability";
import {
	appealDeadlineText,
	endTimeText,
	measureBasisText,
	measureStateBadge,
	scheduledTerminationText,
} from "./measure";

interface ActiveMeasureCardProps {
	measure: Measure;
	endPending: boolean;
	onEnd: (measure: Measure) => void;
}

function timeText(value: Measure["createTime"]): string {
	return value ? formatDateTimeShort(timestampDate(value)) : "-";
}

function ActiveMeasureCard({
	measure,
	endPending,
	onEnd,
}: ActiveMeasureCardProps) {
	const appealDeadline = appealDeadlineText(measure);
	const endTime = endTimeText(measure);
	const endReason = measure.canEnd
		? undefined
		: unavailableLabels(measure.endUnavailabilities)[0];
	return (
		<div className="audit-notice rejected suspension-banner">
			<div className="audit-notice-icon">
				<MaterialSymbol name="block" fill />
			</div>
			<div className="audit-notice-content">
				<div className="audit-notice-title">
					{measureStateBadge(measure.state, measure.kind).label}
				</div>
				<div className="audit-notice-text">
					依據：{measureBasisText(measure)}
					<br />
					給賣家的理由：{measure.statement || "-"}
					<br />
					建立時間：{timeText(measure.createTime)}
					{" · "}
					<MeasureActorName actor={measure.creator} />
					{measure.period?.startTime && (
						<>
							<br />
							生效時間：{timeText(measure.period.startTime)}
						</>
					)}
					{endTime && (
						<>
							<br />
							結束時間：{endTime}
						</>
					)}
					{measure.reviewBy && (
						<>
							{" · "}複審期限：{timeText(measure.reviewBy)}
						</>
					)}
					{appealDeadline && (
						<>
							<br />
							{appealDeadline}
						</>
					)}
					{endReason && (
						<>
							<br />
							{endReason}
						</>
					)}
				</div>
			</div>
			<Link className="btn-action gray" href={`/admin/measures/${measure.id}`}>
				查看
			</Link>
			{measure.canEnd && (
				<Button
					variant="outline"
					onClick={() => onEnd(measure)}
					disabled={endPending}
				>
					結束措施
				</Button>
			)}
		</div>
	);
}

export function ScheduledTerminationNotice({
	accountId,
}: {
	accountId: string;
}) {
	const query = useConnectQuery(ModerationAdminService.method.listMeasures, {
		accountId,
		state: MeasureState.SCHEDULED,
		pageSize: 100,
	});
	if (query.isError) {
		return (
			<div className="audit-notice">
				<div className="audit-notice-content">
					<div className="audit-notice-text">
						{connectErrorText(query.error, "預定終止讀取失敗")}
					</div>
				</div>
				<Button variant="outline" onClick={() => void query.refetch()}>
					重試
				</Button>
			</div>
		);
	}
	const text = scheduledTerminationText(query.data?.measures ?? []);
	if (!text) return null;
	return (
		<div className="audit-notice">
			<div className="audit-notice-icon">
				<MaterialSymbol name="schedule" />
			</div>
			<div className="audit-notice-content">
				<div className="audit-notice-text">{text}</div>
			</div>
		</div>
	);
}

export function ActiveMeasureCards({
	active,
	endPending,
	onEnd,
}: {
	active: readonly Measure[];
	endPending: boolean;
	onEnd: (measure: Measure) => void;
}) {
	return (
		<>
			{active.map((measure) => (
				<ActiveMeasureCard
					key={measure.id}
					measure={measure}
					endPending={endPending}
					onEnd={onEnd}
				/>
			))}
		</>
	);
}

export default ActiveMeasureCard;

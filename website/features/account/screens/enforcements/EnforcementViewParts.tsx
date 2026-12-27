"use client";

import {
	type Enforcement,
	EnforcementKind,
	EnforcementState,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	commonPolicyCategory,
	moderationEnforcementKind,
	moderationEnforcementOpenEnded,
	moderationEnforcementState,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import {
	formatReportTime,
	ReportOutcomeChip,
} from "../reports/ReportViewParts";

export function EnforcementHeading({ item }: { item: Enforcement }) {
	const ut = useUiText();
	const state = optionalText(ut, moderationEnforcementState(item.state));
	return (
		<div className="flex items-start justify-between gap-2">
			<strong className="text-base text-hk-heading">
				{optionalText(ut, moderationEnforcementKind(item.kind))}
			</strong>
			{state ? <ReportOutcomeChip text={state} /> : null}
		</div>
	);
}

export function EnforcementFacts({ item }: { item: Enforcement }) {
	const t = useTranslations("account.enforcements");
	const tReport = useTranslations("report");
	const ut = useUiText();
	const category = optionalText(ut, commonPolicyCategory(item.category));
	const hasPeriod =
		item.kind === EnforcementKind.BUYER_RESTRICTION ||
		item.kind === EnforcementKind.ACCOUNT_SUSPENSION;
	const showsEnd = hasPeriod && item.state !== EnforcementState.REVOKED;
	const end = item.endTime
		? formatReportTime(item.endTime)
		: ut(moderationEnforcementOpenEnded());
	return (
		<>
			{category ? (
				<p className="m-0 text-sm text-hk-body">
					{tReport("reasonLine", { category })}
				</p>
			) : null}
			<p className="m-0 text-xs text-hk-muted">
				{t("startLine", { time: formatReportTime(item.createTime) })}
			</p>
			{showsEnd ? (
				<p className="m-0 text-xs text-hk-muted">
					{t("endLine", { time: end })}
				</p>
			) : null}
		</>
	);
}

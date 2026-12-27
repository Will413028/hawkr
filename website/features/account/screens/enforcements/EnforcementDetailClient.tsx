"use client";

import { errorText } from "@hawkr/api/connect/errors";
import {
	type Enforcement,
	EnforcementState,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { MeasureRequestKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	moderationEnforcementAppealBlockedAppealed,
	moderationEnforcementAppealBlockedExpired,
	moderationEnforcementAppealBlockedRevoked,
	moderationEnforcementKindEffect,
	moderationReportTargetKind,
	sellerMeasureRequestStateWithKind,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import AppealForm from "@/features/enforcement/AppealForm";
import { useMyEnforcement } from "@/features/enforcement/hooks";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import {
	formatReportTime,
	ReportOutcomeChip,
} from "../reports/ReportViewParts";
import { EnforcementFacts, EnforcementHeading } from "./EnforcementViewParts";

function Section({
	title,
	children,
}: {
	title: string;
	children: React.ReactNode;
}) {
	return (
		<section className="flex flex-col gap-1">
			<h2 className="m-0 text-base font-semibold">{title}</h2>
			{children}
		</section>
	);
}

function blockedReason(item: Enforcement) {
	if (item.appeal) return moderationEnforcementAppealBlockedAppealed();
	if (item.state === EnforcementState.REVOKED) {
		return moderationEnforcementAppealBlockedRevoked();
	}
	return moderationEnforcementAppealBlockedExpired();
}

export default function EnforcementDetailClient({
	enforcementId,
}: {
	enforcementId: string;
}) {
	const t = useTranslations("account.enforcements");
	const tReport = useTranslations("report");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const { enforcement, loading, error, notFound, refetch, adopt } =
		useMyEnforcement(enforcementId);
	const [staleMessage, setStaleMessage] = React.useState<string>();

	const title = t("detailTitle");
	const backLink = (
		<Link
			href="/account/enforcements"
			className="text-sm font-bold text-[var(--hkui-primary)]"
		>
			{t("backToList")}
		</Link>
	);

	if (!enforcement) {
		return (
			<SellerPageShell title={title} actions={backLink}>
				{error && !loading ? (
					<Card
						data-testid={notFound ? "enforcement-not-found" : undefined}
						className="flex flex-col items-center gap-3 p-6 text-center"
					>
						<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
							{errorText(error, defaults)}
						</p>
						{notFound ? null : (
							<Button variant="bordered" color="default" onClick={refetch}>
								{tReport("retry")}
							</Button>
						)}
					</Card>
				) : (
					<p className="text-sm text-foreground-soft">{tReport("loading")}</p>
				)}
			</SellerPageShell>
		);
	}

	const item = enforcement;
	const effect = optionalText(
		ut,
		item.state === EnforcementState.ACTIVE
			? moderationEnforcementKindEffect(item.kind)
			: undefined,
	);
	const hidden = item.hiddenContent;
	const appeal = item.appeal;
	const appealState = appeal
		? optionalText(
				ut,
				sellerMeasureRequestStateWithKind(appeal.state, {
					kind: MeasureRequestKind.APPEAL,
				}),
			)
		: undefined;

	return (
		<SellerPageShell title={title} actions={backLink}>
			<Card className="flex flex-col gap-3 p-5">
				<EnforcementHeading item={item} />
				<EnforcementFacts item={item} />
				{item.statement ? (
					<Section title={t("statement")}>
						<p className="m-0 whitespace-pre-wrap text-sm text-hk-body">
							{item.statement}
						</p>
					</Section>
				) : null}
				{effect ? (
					<Section title={t("scope")}>
						<p className="m-0 text-sm text-hk-body">{effect}</p>
					</Section>
				) : null}
				{hidden ? (
					<Section title={t("hiddenContent")}>
						<p className="m-0 text-xs text-hk-muted">
							{optionalText(ut, moderationReportTargetKind(hidden.kind))}
						</p>
						<p className="m-0 whitespace-pre-wrap text-sm text-hk-body">
							{hidden.body}
						</p>
					</Section>
				) : null}
				{item.state !== EnforcementState.REVOKED && item.appealDeadline ? (
					<p className="m-0 text-sm text-hk-body">
						{t("deadlineLine", {
							time: formatReportTime(item.appealDeadline),
						})}
					</p>
				) : null}
				<Section title={t("appealHeading")}>
					{appeal ? (
						<div className="flex flex-col gap-1">
							{appealState ? (
								<div>
									<ReportOutcomeChip text={appealState} />
								</div>
							) : null}
							<p className="m-0 text-xs text-hk-muted">
								{t("appealSubmittedAt", {
									time: formatReportTime(appeal.submitTime),
								})}
							</p>
							<p className="m-0 whitespace-pre-wrap text-sm text-hk-body">
								{appeal.reason}
							</p>
							{appeal.decideTime ? (
								<p className="m-0 text-xs text-hk-muted">
									{t("decidedAt", {
										time: formatReportTime(appeal.decideTime),
									})}
								</p>
							) : null}
							{appeal.decisionReason ? (
								<>
									<h3 className="m-0 text-sm font-semibold">
										{t("decisionReason")}
									</h3>
									<p className="m-0 whitespace-pre-wrap text-sm text-hk-body">
										{appeal.decisionReason}
									</p>
								</>
							) : null}
						</div>
					) : null}
					{staleMessage ? (
						<p
							className="m-0 text-sm font-semibold text-danger-700"
							role="alert"
						>
							{staleMessage}
						</p>
					) : null}
					{item.canAppeal ? (
						<AppealForm
							key={item.id}
							enforcementId={item.id}
							onSubmitted={(latest) => {
								setStaleMessage(undefined);
								adopt(latest);
							}}
							onStale={(message) => {
								setStaleMessage(message);
								refetch();
							}}
						/>
					) : (
						<p className="m-0 text-sm text-hk-muted">
							{ut(blockedReason(item))}
						</p>
					)}
				</Section>
			</Card>
		</SellerPageShell>
	);
}

"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { commonPolicyCategory } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { useMyReport } from "@/features/report/hooks";
import { reportOutcomeMessage } from "@/features/report/report-logic";
import SupplementDialog from "@/features/report/SupplementDialog";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import {
	formatReportTime,
	ReportOutcomeChip,
	ReportTargetName,
} from "./ReportViewParts";

export default function StoreReportDetailClient({
	reportId,
}: {
	reportId: string;
}) {
	const t = useTranslations("report");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const { detail, loading, error, notFound, refetch, adopt, invalidate } =
		useMyReport(reportId);
	const [supplementOpen, setSupplementOpen] = React.useState(false);
	const [staleMessage, setStaleMessage] = React.useState<string>();

	const backLink = (
		<Link
			href="/account/reports"
			className="text-sm font-bold text-[var(--hkui-primary)]"
		>
			{t("backToList")}
		</Link>
	);
	const title = t("detailTitle");

	if (!detail?.report) {
		if (error) {
			return (
				<SellerPageShell title={title} actions={backLink}>
					<Card
						data-testid={notFound ? "store-report-not-found" : undefined}
						className="flex flex-col items-center gap-3 p-6 text-center"
					>
						<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
							{errorText(error, defaults)}
						</p>
						{notFound ? null : (
							<Button variant="bordered" color="default" onClick={refetch}>
								{t("retry")}
							</Button>
						)}
					</Card>
				</SellerPageShell>
			);
		}
		return (
			<SellerPageShell title={title} actions={backLink}>
				<p className="text-sm text-foreground-soft">{t("loading")}</p>
			</SellerPageShell>
		);
	}

	const r = detail.report;
	const outcome = optionalText(ut, reportOutcomeMessage(r));
	const category = optionalText(ut, commonPolicyCategory(r.category));
	const [first, ...supplements] = detail.submissions;
	return (
		<SellerPageShell title={title} actions={backLink}>
			<Card className="flex flex-col gap-3 p-5">
				<div className="flex items-start justify-between gap-2">
					<strong className="text-lg text-hk-heading">
						<ReportTargetName item={r} />
					</strong>
					{outcome ? <ReportOutcomeChip text={outcome} /> : null}
				</div>
				{category ? (
					<p className="m-0 text-sm text-hk-body">
						{t("reasonLine", { category })}
					</p>
				) : null}
				{first?.orderNo ? (
					<p className="m-0 text-sm text-hk-body">
						{t("orderNoLine", { orderNo: first.orderNo })}
					</p>
				) : null}
				{r.decisionNote ? (
					<section className="flex flex-col gap-1">
						<h2 className="m-0 text-base font-semibold">
							{t("resolutionNote")}
						</h2>
						<p
							data-testid="store-report-resolution-note"
							className="m-0 whitespace-pre-wrap text-sm text-hk-body"
						>
							{r.decisionNote}
						</p>
					</section>
				) : null}
				<section className="flex flex-col gap-1">
					<h2 className="m-0 text-base font-semibold">{t("yourReport")}</h2>
					<p className="m-0 text-xs text-hk-muted">
						{formatReportTime(first?.createTime)}
					</p>
					{first?.description ? (
						<p className="m-0 whitespace-pre-wrap text-sm text-hk-body">
							{first.description}
						</p>
					) : null}
					{first && first.evidenceCount > 0 ? (
						<p className="m-0 text-xs text-hk-muted">
							{t("evidenceCount", { count: first.evidenceCount })}
						</p>
					) : null}
				</section>
				<section className="flex flex-col gap-2">
					<h2 className="m-0 text-base font-semibold">
						{t("supplementsHeading", {
							count: supplements.length,
							max: detail.supplementMax,
						})}
					</h2>
					{supplements.map((s) => {
						const supplementCategory = optionalText(
							ut,
							commonPolicyCategory(s.category),
						);
						return (
							<div
								key={`${s.createTime?.seconds}.${s.createTime?.nanos}`}
								className="flex flex-col gap-1"
							>
								<p className="m-0 text-xs text-hk-muted">
									{formatReportTime(s.createTime)}
								</p>
								{supplementCategory ? (
									<p className="m-0 text-sm text-hk-body">
										{t("reasonLine", { category: supplementCategory })}
									</p>
								) : null}
								{s.orderNo ? (
									<p className="m-0 text-sm text-hk-body">
										{t("orderNoLine", { orderNo: s.orderNo })}
									</p>
								) : null}
								<p className="m-0 whitespace-pre-wrap text-sm text-hk-body">
									{s.description}
								</p>
								{s.evidenceCount > 0 ? (
									<p className="m-0 text-xs text-hk-muted">
										{t("evidenceCount", { count: s.evidenceCount })}
									</p>
								) : null}
							</div>
						);
					})}
				</section>
				{staleMessage ? (
					<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
						{staleMessage}
					</p>
				) : null}
				{detail.canSupplement ? (
					<Button onClick={() => setSupplementOpen(true)}>
						{t("supplementButton")}
					</Button>
				) : null}
			</Card>
			<SupplementDialog
				open={supplementOpen}
				onClose={() => setSupplementOpen(false)}
				reportId={reportId}
				targetKind={r.target?.kind ?? ReportTargetKind.UNSPECIFIED}
				defaultCategory={r.category}
				onAdded={(latest) => {
					setStaleMessage(undefined);
					adopt(latest);
				}}
				onStale={(message) => {
					setStaleMessage(message);
					void invalidate();
				}}
			/>
		</SellerPageShell>
	);
}

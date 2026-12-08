"use client";

import * as React from "react";
import { BackLink } from "@/components/shared/BackLink";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Chip } from "@/components/ui";
import Button from "@/components/ui/Button";
import { SellerTaxReviewStatus } from "@/lib/codemeta/enums";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import {
	useAcceptSelfIssueAttestation,
	useSelfIssueAttestation,
} from "@/lib/hooks/useSelfIssueAttestation";
import { useSellerTaxProfile } from "@/lib/hooks/useSellerInvoiceRemedy";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { SellerCardGridSkeleton } from "../../components/SellerSkeletons";
import {
	SELF_ISSUE_CONSENT_LABEL,
	SELF_ISSUE_DEADLINE_NOTICE,
	SELF_ISSUE_TERM_POINTS,
} from "./selfIssueTerms";

const OVERVIEW_HREF = "/seller-center/invoices";
const TAX_STATUS_HREF = "/seller-center/invoices/tax-status";

const TERMS_FULLTEXT_HREF = "/terms#fees";

export function SelfIssueTermsPage() {
	const router = useObservedRouter("seller_invoice_self_issue_terms");
	const { attestation, taxProfileMissing, loading, error, refresh } =
		useSelfIssueAttestation();
	const { profile, notStarted, loading: taxLoading } = useSellerTaxProfile();

	const currentTermsVersion = attestation?.currentTermsVersion ?? "";
	const accept = useAcceptSelfIssueAttestation(currentTermsVersion);
	const [checked, setChecked] = React.useState(false);

	if (loading || taxLoading) {
		return (
			<SellerPageShell title="自行開票責任條款" eyebrow="發票與稅籍">
				<SellerCardGridSkeleton
					variant="panel"
					count={2}
					className="mt-4 flex flex-col-reverse gap-4 md:grid md:grid-cols-[minmax(0,1fr)_360px] md:items-start"
				/>
			</SellerPageShell>
		);
	}

	if (error) {
		return (
			<SellerPageShell title="自行開票責任條款" eyebrow="發票與稅籍">
				<div className="seller-card mt-4 p-6 text-center">
					<p className="text-sm font-extrabold text-foreground">
						讀取條款資料時發生問題。
					</p>
					<div className="mt-4">
						<Button variant="bordered" size="sm" onClick={() => void refresh()}>
							重試
						</Button>
					</div>
				</div>
			</SellerPageShell>
		);
	}

	if (taxProfileMissing || notStarted) {
		return (
			<SellerPageShell
				title="自行開票責任條款"
				eyebrow="發票與稅籍"
				subtitle="稅務身分審核完成前，發票由你自行開立與交付。"
			>
				<BackLink fallbackHref={OVERVIEW_HREF}>回發票與稅籍</BackLink>
				<section
					role="status"
					className="seller-card mt-4 flex flex-col gap-2 p-5"
				>
					<strong className="text-sm font-extrabold text-foreground">
						還沒有稅務身分資料
					</strong>
					<p className="m-0 text-[0.6875rem] leading-relaxed text-foreground-soft">
						{
							"這份條款是送出稅務身分審核時要具結的內容。請先填寫稅籍資料並送出審核。"
						}
					</p>
					<div className="mt-1">
						<Button href={TAX_STATUS_HREF} variant="bordered" size="sm">
							前往稅務身分
						</Button>
					</div>
				</section>
			</SellerPageShell>
		);
	}

	const reviewStatus = notStarted
		? SellerTaxReviewStatus.NOT_STARTED
		: (profile?.reviewStatus ?? "");
	const canAccept = reviewStatus === SellerTaxReviewStatus.SUBMITTED;

	const onAccept = () => {
		accept.accept();
		router.push(`${TAX_STATUS_HREF}?submitted=1`);
	};

	return (
		<SellerPageShell
			title="自行開票責任條款"
			eyebrow="發票與稅籍"
			subtitle="稅務身分審核完成前，發票由你自行開立與交付。"
		>
			<BackLink fallbackHref={OVERVIEW_HREF}>回發票與稅籍</BackLink>

			<div className="mt-4 flex flex-col-reverse gap-4 md:grid md:grid-cols-[minmax(0,1fr)_360px] md:items-start">
				<section className="seller-card p-5">
					<h2 className="text-sm font-extrabold text-foreground">
						審核期間的開票責任
					</h2>
					<ol className="mt-3 flex flex-col gap-3">
						{SELF_ISSUE_TERM_POINTS.map((point, i) => (
							<li key={point.title} className="flex gap-3">
								<span className="w-5 h-5 rounded-full bg-hk-accent text-white text-[0.625rem] font-extrabold grid place-items-center shrink-0 mt-[2px]">
									{i + 1}
								</span>
								<span className="flex flex-col gap-[2px] min-w-0">
									<strong className="text-xs font-extrabold text-foreground">
										{point.title}
									</strong>
									<small className="text-[0.6875rem] leading-relaxed text-foreground-soft">
										{point.description}
									</small>
								</span>
							</li>
						))}
					</ol>
					<p className="mt-4 pt-3 border-t border-divider text-[0.625rem] text-foreground-soft">
						版本 {currentTermsVersion || "—"}
					</p>
				</section>

				<section className="seller-card p-5 md:sticky md:top-4">
					<div className="flex items-center gap-2 mb-3">
						<h2 className="text-sm font-extrabold text-foreground flex-1">
							具結
						</h2>

						<Chip
							variant="flat"
							color={attestation?.effective ? "success" : "warning"}
							size="sm"
						>
							{attestation?.effective ? "已同意" : "尚未同意"}
						</Chip>
					</div>

					{canAccept ? (
						<>
							<label className="flex items-start gap-3 cursor-pointer">
								<input
									type="checkbox"
									className="w-[18px] h-[18px] accent-hkui-primary shrink-0 mt-[1px]"
									checked={checked}
									onChange={(e) => setChecked(e.target.checked)}
								/>
								<span className="text-[0.6875rem] leading-relaxed text-foreground">
									{SELF_ISSUE_CONSENT_LABEL}
								</span>
							</label>
							<div className="mt-4 flex flex-col gap-2">
								<Button
									variant="solid"
									size="sm"
									isLoading={accept.accepting}
									loadingLabel="送出中…"
									disabled={!checked || !currentTermsVersion}
									onClick={onAccept}
								>
									同意並繼續接單
								</Button>
								{!checked ? (
									<small
										role="status"
										className="text-[0.625rem] text-foreground-soft"
									>
										請先勾選上方同意項目
									</small>
								) : null}
								{accept.error ? (
									<small
										role="alert"
										className="text-[0.625rem] text-danger-700"
									>
										條款已更新或送出失敗，請重新整理後再同意。
									</small>
								) : null}
							</div>
						</>
					) : (
						<dl className="flex flex-col gap-2 text-[0.6875rem]">
							<Row
								label="接受時間"
								value={
									attestation?.acceptedAt
										? formatTaipeiDateTime(attestation.acceptedAt)
										: "尚未接受"
								}
							/>
							<Row label="條款版本" value={attestation?.termsVersion || "—"} />
						</dl>
					)}

					<div className="mt-4">
						<Button
							href={TERMS_FULLTEXT_HREF}
							variant="light"
							size="sm"
							target="_blank"
							rel="noopener noreferrer"
						>
							閱讀條款全文
						</Button>
					</div>
				</section>
			</div>

			<p
				role="status"
				className="mt-4 p-[12px_14px] rounded-hkui-lg border border-warning-200 bg-warning-50 text-[0.6875rem] leading-relaxed text-hk-ink-800"
			>
				{SELF_ISSUE_DEADLINE_NOTICE}
			</p>

			<p className="mt-3 text-[0.625rem] text-foreground-soft">
				想查看目前的審核進度，回到{" "}
				<Link href={TAX_STATUS_HREF} className="text-hk-accent underline">
					稅務身分
				</Link>
				。
			</p>
		</SellerPageShell>
	);
}

function Row({ label, value }: { label: string; value: string }) {
	return (
		<div className="flex items-baseline justify-between gap-3">
			<dt className="text-foreground-soft shrink-0">{label}</dt>
			<dd className="font-extrabold text-foreground text-right min-w-0 truncate">
				{value}
			</dd>
		</div>
	);
}

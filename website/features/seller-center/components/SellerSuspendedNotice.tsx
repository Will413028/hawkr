"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	MeasureKind,
	type StoreClosing,
	StoreClosingKind,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { commonUnknown, moderationMeasureState } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { useSellerIdentity } from "@/components/shared/useSellerIdentity";
import Button from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { Chip } from "@/components/ui/Chip";
import AppealEntry from "@/features/seller/measures/AppealEntry";
import { measureNotes } from "@/features/seller/measures/MeasureCard";
import {
	MEASURES_PATH,
	measureHref,
	measureMeta,
	measureStatusChips,
	measureTitle,
} from "@/features/seller/measures/measureDisplay";
import RemediationEntry, {
	MEASURE_ACTION_CLASS,
} from "@/features/seller/measures/RemediationEntry";
import { toast } from "@/lib/feedback/toast";
import { useSellerMeasures } from "@/lib/hooks/useSellerMeasures";
import { useInvalidateSellerSelf } from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { EARNINGS_PATH } from "@/lib/seller/earnings-path";
import type { SellerMeasure } from "@/lib/seller/measures";
import { cancelMyStoreClosing } from "@/lib/seller/repo";
import { activeCapabilities } from "@/lib/seller/store";
import { isPageAvailable } from "./pageCapabilities";

const SUSPENSION_NOTICE = "帳號已被平台停權";

const ACTIVE_MEASURES_HEADING = "生效中的措施";
const LOADING_TEXT = "載入中…";

const TERMINATION_SUPPORT_HEADING = "對終止決定有疑義？";
const SUPPORT_BODY =
	"到措施與申覆查看措施內容與期間，並可對仍可申覆的措施提出申覆。";
const SUPPORT_ACTION = "措施與申覆";

export const TERMINATION_REASON_HEADING = "終止原因";

const WHITELIST_LINKS = [
	{
		href: "/seller-center/me",
		title: "商店設定",
		description: "檢視商店資料；需要時可以在這裡關閉商店。",
	},
	{
		href: "/seller-center/orders",
		title: "訂單管理",
		description: "既有訂單的出貨、狀態更新與售後處理，仍可正常使用。",
	},
	{
		href: "/seller-center/notifications",
		title: "通知",
		description: "查看訂單與平台通知，掌握必要動態。",
	},
] as const;

export default function SellerSuspendedNotice() {
	const { isSuspended, seller } = useSellerIdentity();
	if (seller?.closing) {
		return <ClosingNotice closing={seller.closing} suspended={isSuspended} />;
	}
	if (seller && !isSuspended) return <BackToWork />;
	return <SuspendedNotice />;
}

function BackToWork() {
	const router = useObservedRouter("seller_suspended_notice");
	React.useEffect(() => {
		router.replace("/seller-center/dashboard");
	}, [router]);
	return null;
}

function SuspendedNotice() {
	const measures = useSellerMeasures(MeasureState.ACTIVE);
	const { loading } = useSellerIdentity();
	return (
		<SellerPageShell
			title="商店已暫停營業"
			subtitle="你的商家帳號目前處於停權狀態，商品已從市集下架、無法新增或變更上架商品。已成立的訂單仍可依下方白名單功能繼續處理。"
		>
			<StatusCard text={loading ? LOADING_TEXT : SUSPENSION_NOTICE} />
			<ActiveMeasures {...measures} heading={ACTIVE_MEASURES_HEADING} />
			<WhitelistLinks heading="停權期間仍可使用" />
		</SellerPageShell>
	);
}

function closingReason(closing: StoreClosing) {
	if (closing.reasons.includes(StoreClosingKind.ACCOUNT_DELETION)) {
		return "deletionNotice";
	}
	if (closing.reasons.includes(StoreClosingKind.TERMINATION)) {
		return "terminationNotice";
	}
	return "ownerNotice";
}

function ClosingNotice({
	closing,
	suspended,
}: {
	closing: StoreClosing;
	suspended: boolean;
}) {
	const t = useTranslations("seller.closing");
	const tEarnings = useTranslations("sellerCenter.earnings");
	const terminated = closing.reasons.includes(StoreClosingKind.TERMINATION);

	return (
		<SellerPageShell title={t("title")}>
			<StatusCard
				text={t(closingReason(closing), {
					count: closing.unsettledOrderCount,
				})}
			>
				{closing.canCancel && <CancelClosingButton />}
			</StatusCard>
			{closing.hasUnsettledPayouts && (
				<Card className="flex flex-col gap-3 p-5">
					<p className="m-0 text-sm leading-[1.6] text-[var(--hkui-foreground-soft)]">
						{t("payoutNotice")}
					</p>
					<Link
						href={EARNINGS_PATH}
						className="w-fit text-sm font-bold text-[var(--hkui-primary)]"
					>
						{tEarnings("viewEarnings")}
					</Link>
				</Card>
			)}
			{suspended && <ClosingMeasures terminated={terminated} />}
			<WhitelistLinks heading="目前仍可使用" />
			{terminated && <TerminationSupport />}
		</SellerPageShell>
	);
}

function ClosingMeasures({ terminated }: { terminated: boolean }) {
	const measures = useSellerMeasures(MeasureState.ACTIVE);
	const terminatedByMeasure = measures.records.some(
		(m) => m.kind === MeasureKind.TERMINATION,
	);
	return (
		<ActiveMeasures
			{...measures}
			heading={
				terminated || terminatedByMeasure
					? TERMINATION_REASON_HEADING
					: ACTIVE_MEASURES_HEADING
			}
		/>
	);
}

function CancelClosingButton() {
	const t = useTranslations("seller.closing");
	const defaults = useDefaultErrorText();
	const invalidate = useInvalidateSellerSelf();
	const [busy, setBusy] = React.useState(false);
	const [error, setError] = React.useState<string | null>(null);

	const cancel = async () => {
		if (busy) return;
		setBusy(true);
		setError(null);
		try {
			await cancelMyStoreClosing();
			toast.success(t("cancelled"));
			await invalidate();
		} catch (e) {
			setError(errorText(e, defaults));
			setBusy(false);
		}
	};

	return (
		<div className="flex flex-col items-start gap-2 sm:items-end">
			<Button
				variant="bordered"
				onClick={() => void cancel()}
				isLoading={busy}
				loadingLabel={t("cancel")}
			>
				{t("cancel")}
			</Button>
			{error ? (
				<p className="m-0 text-sm text-[var(--hkui-danger-text)]" role="alert">
					{error}
				</p>
			) : null}
		</div>
	);
}

function StatusCard({
	text,
	children,
}: {
	text: string;
	children?: React.ReactNode;
}) {
	return (
		<Card className="flex flex-col gap-4 p-6 sm:flex-row sm:items-center">
			<div
				className="flex size-16 shrink-0 items-center justify-center"
				aria-hidden="true"
			>
				<AppIcon name="danger" size={64} />
			</div>
			<div className="flex flex-1 flex-col gap-1.5">
				<span className="inline-flex w-fit text-[0.8125rem] font-bold uppercase tracking-normal text-[var(--hkui-danger-text)]">
					帳號狀態
				</span>
				<strong className="text-lg text-[var(--hkui-foreground)]">
					{text}
				</strong>
			</div>
			{children}
		</Card>
	);
}

function WhitelistLinks({ heading }: { heading: string }) {
	const { seller } = useSellerIdentity();
	const capabilities = activeCapabilities(seller);
	const links = WHITELIST_LINKS.filter((link) =>
		isPageAvailable(link.href, capabilities),
	);
	return (
		<section className="flex flex-col gap-3">
			<h2 className="m-0 text-base font-extrabold text-[var(--hkui-foreground)]">
				{heading}
			</h2>
			<div className="grid gap-3 sm:grid-cols-2">
				{links.map((link) => (
					<Card
						key={link.href}
						as={Link}
						href={link.href}
						isHoverable
						className="flex flex-col gap-1.5 p-5 no-underline"
					>
						<strong className="text-[0.9375rem] text-[var(--hkui-foreground)]">
							{link.title}
						</strong>
						<span className="text-[0.8125rem] leading-[1.6] text-[var(--hkui-foreground-soft)]">
							{link.description}
						</span>
					</Card>
				))}
			</div>
		</section>
	);
}

interface ActiveMeasuresState {
	records: SellerMeasure[];
	loading: boolean;
	error: string | null;
}

function TerminationSupport() {
	return (
		<section className="flex flex-col gap-3">
			<h2 className="m-0 text-base font-extrabold text-[var(--hkui-foreground)]">
				{TERMINATION_SUPPORT_HEADING}
			</h2>
			<Card className="flex flex-col gap-3 p-5">
				<p className="m-0 text-sm leading-[1.6] text-[var(--hkui-foreground-soft)]">
					{SUPPORT_BODY}
				</p>
				<Link
					href={MEASURES_PATH}
					className="w-fit text-sm font-bold text-[var(--hkui-primary)]"
				>
					{SUPPORT_ACTION}
				</Link>
			</Card>
		</section>
	);
}

function ActiveMeasures({
	records,
	loading,
	error,
	heading,
}: ActiveMeasuresState & { heading: string }) {
	return (
		<section className="flex flex-col gap-3">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<h2 className="m-0 text-base font-extrabold text-[var(--hkui-foreground)]">
					{heading}
				</h2>
				<Link
					href={MEASURES_PATH}
					className="text-sm font-bold text-[var(--hkui-primary)]"
				>
					查看全部措施與申覆
				</Link>
			</div>
			{loading ? (
				<Card className="p-6 text-sm text-[var(--hkui-foreground-soft)]">
					載入中…
				</Card>
			) : error ? (
				<Card className="p-6 text-sm text-[var(--hkui-foreground-soft)]">
					{error}
				</Card>
			) : (
				records.map((measure) => (
					<ActiveMeasureCard key={measure.id} measure={measure} />
				))
			)}
		</section>
	);
}

function ActiveMeasureCard({ measure }: { measure: SellerMeasure }) {
	const ut = useUiText();
	const chips = measureStatusChips(ut, measure);
	const meta = measureMeta(ut, measure);
	return (
		<Card className="flex flex-col gap-3 p-5">
			<div className="flex flex-wrap items-start justify-between gap-3">
				<div className="flex flex-col gap-1">
					<strong className="text-[0.9375rem] text-[var(--hkui-foreground)]">
						{measureTitle(ut, measure)}
					</strong>
					{meta && (
						<span className="text-xs text-[var(--hkui-foreground-muted)]">
							{meta}
						</span>
					)}
				</div>
				{chips.length > 0 && (
					<div className="flex flex-wrap items-center gap-2">
						{chips.map((chip) => (
							<Chip
								key={chip.label}
								variant="flat"
								color={chip.color}
								size="sm"
							>
								{chip.label}
							</Chip>
						))}
					</div>
				)}
			</div>
			{measure.statement && (
				<p className="m-0 text-sm leading-[1.6] text-[var(--hkui-foreground-soft)]">
					{measure.statement}
				</p>
			)}
			{measureNotes(ut, measure).map((note) => (
				<p
					key={note}
					className="m-0 text-xs leading-[1.6] text-[var(--hkui-foreground-muted)]"
				>
					{note}
				</p>
			))}
			<div className="flex flex-wrap items-center justify-end gap-3">
				<Link
					href={measureHref(measure)}
					className="text-sm font-bold text-[var(--hkui-primary)]"
				>
					查看措施
				</Link>
				<RemediationEntry
					measure={measure}
					buttonClassName={MEASURE_ACTION_CLASS}
				/>
				<AppealEntry measure={measure} />
			</div>
		</Card>
	);
}

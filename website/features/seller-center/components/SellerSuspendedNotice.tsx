"use client";

import {
	MeasureKind,
	MeasureState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { commonUnknown, sellerMeasureState } from "@hawkr/ui-text/keys";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { useSellerIdentity } from "@/components/shared/useSellerIdentity";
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
import { useSellerMeasures } from "@/lib/hooks/useSellerMeasures";
import { useUiText } from "@/lib/i18n/ui-text";
import type { SellerMeasure } from "@/lib/seller/measures";
import { activeCapabilities } from "@/lib/seller/store";
import { isPageAvailable } from "./pageCapabilities";

const SUSPENSION_NOTICE = "帳號已被平台停權";

const UNRESOLVED_STATUS = "商店已暫停營業";
const LOADING_TEXT = "載入中…";

const TERMINATION_SUPPORT_HEADING = "對終止決定有疑義？";
const SUPPORT_BODY =
	"到措施與申覆查看措施內容與期間，並可對仍可申覆的措施提出申覆。";
const SUPPORT_ACTION = "措施與申覆";

export const TERMINATION_REASON_HEADING = "終止原因";

export const TERMINATION_SUBTITLE =
	"店家已暫停營業，已成立的訂單仍需完成；訂單完成後店家會關閉。終止生效後 6 個月內申覆成立，可恢復同一家店。";

export const PENDING_DELETION_NOTICE =
	"帳號刪除處理中，等待未結訂單完成；期間只能處理訂單與售後";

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
	{
		href: "/seller-center/invoices/tax-status",
		title: "稅務身分",
		description: "查看稅務身分的審核進度與補件備註，仍可辦理。",
	},
	{
		href: "/seller-center/invoices/appeals",
		title: "買家發票申訴",
		description: "回覆買家提出的未收到發票申訴，逾期未回覆會再累積違規。",
	},
] as const;

export default function SellerSuspendedNotice() {
	const { isPendingDeletion, isSuspended } = useSellerIdentity();
	return isPendingDeletion && !isSuspended ? (
		<NoticeFrame pendingOnly terminated={false} measures={null} />
	) : (
		<SuspendedNotice />
	);
}

function SuspendedNotice() {
	const measures = useSellerMeasures(MeasureState.ACTIVE);
	const terminated = measures.records.some(
		(m) => m.kind === MeasureKind.TERMINATION,
	);
	return (
		<NoticeFrame
			pendingOnly={false}
			terminated={terminated}
			measures={measures}
		/>
	);
}

interface ActiveMeasuresState {
	records: SellerMeasure[];
	loading: boolean;
	error: string | null;
}

function NoticeFrame({
	pendingOnly,
	terminated,
	measures,
}: {
	pendingOnly: boolean;
	terminated: boolean;
	measures: ActiveMeasuresState | null;
}) {
	const { loading, seller } = useSellerIdentity();
	const ut = useUiText();
	const terminationTitle = ut(
		sellerMeasureState(MeasureState.ACTIVE, {
			kind: MeasureKind.TERMINATION,
		}) ?? commonUnknown(),
	);
	const unresolved =
		!pendingOnly &&
		!terminated &&
		measures !== null &&
		(measures.loading || !!measures.error);
	const capabilities = activeCapabilities(seller);
	const links = WHITELIST_LINKS.filter((link) =>
		isPageAvailable(link.href, capabilities),
	);

	return (
		<SellerPageShell
			title={
				pendingOnly
					? "帳號刪除處理中"
					: terminated
						? terminationTitle
						: "商店已暫停營業"
			}
			subtitle={
				pendingOnly
					? undefined
					: unresolved
						? undefined
						: terminated
							? TERMINATION_SUBTITLE
							: "你的商家帳號目前處於停權狀態，商品已從市集下架、無法新增或變更上架商品。已成立的訂單仍可依下方白名單功能繼續處理。"
			}
		>
			<Card className="flex flex-col gap-4 p-6 sm:flex-row sm:items-center">
				<div
					className="flex size-16 shrink-0 items-center justify-center"
					aria-hidden="true"
				>
					<AppIcon name="danger" size={64} />
				</div>
				<div className="flex flex-col gap-1.5">
					<span className="inline-flex w-fit text-[0.8125rem] font-bold uppercase tracking-normal text-[var(--hkui-danger-text)]">
						帳號狀態
					</span>
					<strong className="text-lg text-[var(--hkui-foreground)]">
						{loading || (unresolved && measures?.loading)
							? LOADING_TEXT
							: pendingOnly
								? PENDING_DELETION_NOTICE
								: unresolved
									? UNRESOLVED_STATUS
									: terminated
										? terminationTitle
										: SUSPENSION_NOTICE}
					</strong>
				</div>
			</Card>

			{measures && (
				<ActiveMeasures
					{...measures}
					heading={terminated ? TERMINATION_REASON_HEADING : "生效中的措施"}
				/>
			)}

			<section className="flex flex-col gap-3">
				<h2 className="m-0 text-base font-extrabold text-[var(--hkui-foreground)]">
					{pendingOnly || terminated || unresolved
						? "目前仍可使用"
						: "停權期間仍可使用"}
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
			{terminated && <TerminationSupport />}
		</SellerPageShell>
	);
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

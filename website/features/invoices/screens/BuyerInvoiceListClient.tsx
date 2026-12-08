"use client";

import { useSearchParams } from "next/navigation";
import * as React from "react";
import Link from "@/components/shared/Link";
import Pagination from "@/components/shared/Pagination";
import { ScFilters, ScPill } from "@/components/shared/ScPrimitives";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { Chip } from "@/components/ui/Chip";
import { Input } from "@/components/ui/Input";
import { AccountEmptyStateIcon } from "@/features/account/components/AccountEmptyIcon";
import { INVOICE_LIST_TEXT } from "@/features/invoices/i18n";
import {
	INVOICE_DOCUMENT_KIND_LABEL,
	INVOICE_DOCUMENT_STATUS_LABEL,
	InvoiceDocumentKind,
	InvoiceDocumentStatus,
} from "@/lib/codemeta/enums";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { useBuyerInvoiceDocuments } from "@/lib/hooks/useBuyerInvoiceDocuments";
import { usePathname } from "@/lib/intl/navigation";
import { BUYER_DOCUMENTS_PAGE_SIZE } from "@/lib/invoices/buyer-repo";
import { formatInvoiceAmount } from "@/lib/invoices/display";
import { foldInvoiceDocumentStatus } from "@/lib/invoices/documentStatus";
import type { BuyerInvoiceDocumentItem } from "@/lib/invoices/types";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	BuyerInvoiceSkeletonCards,
	BuyerInvoiceSkeletonRows,
} from "../components/BuyerInvoiceListSkeleton";

const T = INVOICE_LIST_TEXT;
const LIST_HREF = "/account/invoices";
const COLUMNS = 6;

const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

function isValidDate(raw: string): boolean {
	return raw === "" || DATE_RE.test(raw);
}

const KIND_FILTERS = [
	{ value: "", label: T.filterAll },
	{ value: InvoiceDocumentKind.B2C, label: "" },
	{ value: InvoiceDocumentKind.B2B, label: "" },
	{ value: InvoiceDocumentKind.RECEIPT, label: "" },
] as const;

export const STATUS_FILTERS = [
	{ value: "", label: T.filterAll },
	{ value: InvoiceDocumentStatus.ISSUED, label: "" },
	{ value: InvoiceDocumentStatus.CANCELLED_BEFORE_ISSUE, label: "" },
	{ value: InvoiceDocumentStatus.NOT_APPLICABLE, label: "" },
	{ value: InvoiceDocumentStatus.RESOLVED_EXTERNALLY, label: "" },
] as const;

function kindLabel(kind: string): string {
	if (!kind) return "—";
	return INVOICE_DOCUMENT_KIND_LABEL[kind] ?? kind;
}

function statusLabel(status: string): string {
	if (!status) return "—";
	return INVOICE_DOCUMENT_STATUS_LABEL[status] ?? status;
}

function detailHref(documentId: string): string {
	return `${LIST_HREF}/${encodeURIComponent(documentId)}`;
}

export default function BuyerInvoiceListClient() {
	const router = useObservedRouter("buyer_invoice_documents");
	const pathname = usePathname() ?? LIST_HREF;
	const searchParams = useSearchParams();

	const dateFrom = searchParams?.get("date_from") ?? "";
	const dateTo = searchParams?.get("date_to") ?? "";
	const documentKind = searchParams?.get("document_kind") ?? "";
	const documentStatus = searchParams?.get("status") ?? "";
	const page = Math.max(1, Number(searchParams?.get("page") ?? "1") || 1);

	const datesValid = isValidDate(dateFrom) && isValidDate(dateTo);

	const setParams = React.useCallback(
		(patch: Record<string, string | null>) => {
			const next = new URLSearchParams(searchParams?.toString() ?? "");
			for (const [key, value] of Object.entries(patch)) {
				if (value === null || value === "") next.delete(key);
				else next.set(key, value);
			}
			if (!("page" in patch)) next.delete("page");
			const qs = next.toString();
			router.replace(qs ? `${pathname}?${qs}` : pathname);
		},
		[pathname, router, searchParams],
	);

	const queryParams = React.useMemo(
		() => ({
			dateFrom,
			dateTo,
			documentKind,
			status: documentStatus,
			page,
			pageSize: BUYER_DOCUMENTS_PAGE_SIZE,
		}),
		[dateFrom, dateTo, documentKind, documentStatus, page],
	);

	const {
		page: result,
		loading,
		refresh,
	} = useBuyerInvoiceDocuments(queryParams, { enabled: datesValid });

	const records = result?.records ?? [];
	const totalPages = result
		? Math.max(1, Math.ceil(result.total / BUYER_DOCUMENTS_PAGE_SIZE))
		: 1;
	const hasFilters = Boolean(
		dateFrom || dateTo || documentKind || documentStatus,
	);
	const failed = datesValid && !loading && !result;

	return (
		<div>
			<SellerPageShell
				title={T.pageTitle}
				eyebrow={T.eyebrow}
				subtitle={T.subtitle(result?.total ?? 0)}
				toolbar={
					<div className="flex flex-col gap-[var(--hkui-space-3)]">
						<ScFilters aria-label={T.filterKindLabel}>
							{KIND_FILTERS.map((item) => (
								<ScPill
									key={item.value || "all-kind"}
									as="button"
									active={documentKind === item.value}
									onClick={() =>
										setParams({ document_kind: item.value || null })
									}
								>
									{item.label || kindLabel(item.value)}
								</ScPill>
							))}
						</ScFilters>
						<ScFilters aria-label={T.filterStatusLabel}>
							{STATUS_FILTERS.map((item) => (
								<ScPill
									key={item.value || "all-status"}
									as="button"
									active={documentStatus === item.value}
									onClick={() => setParams({ status: item.value || null })}
								>
									{item.label || statusLabel(item.value)}
								</ScPill>
							))}
						</ScFilters>
						<div className="flex flex-wrap items-start gap-[var(--hkui-space-3)]">
							<Input
								className="max-w-[13rem]"
								size="lg"
								type="text"
								label={T.dateFrom}
								placeholder={T.datePlaceholder}
								value={dateFrom}
								isInvalid={!isValidDate(dateFrom)}
								errorMessage={isValidDate(dateFrom) ? undefined : T.dateInvalid}
								onChange={(event) =>
									setParams({ date_from: event.target.value || null })
								}
							/>
							<Input
								className="max-w-[13rem]"
								size="lg"
								type="text"
								label={T.dateTo}
								placeholder={T.datePlaceholder}
								value={dateTo}
								isInvalid={!isValidDate(dateTo)}
								errorMessage={isValidDate(dateTo) ? undefined : T.dateInvalid}
								onChange={(event) =>
									setParams({ date_to: event.target.value || null })
								}
							/>
						</div>
					</div>
				}
			>
				<section className="seller-card" aria-busy={loading}>
					{loading ? (
						<span className="sr-only" role="status">
							{T.loading}
						</span>
					) : null}

					<div className="hidden overflow-x-auto md:block">
						<table className="w-full border-collapse text-sm">
							<caption className="sr-only">{T.tableCaption}</caption>
							<thead>
								<tr className="border-b border-divider text-left">
									<th className={TH_CLASS} scope="col">
										{T.colIssuedAt}
									</th>
									<th className={TH_CLASS} scope="col">
										{T.colInvoiceNo}
									</th>
									<th className={TH_CLASS} scope="col">
										{T.colIssuer}
									</th>
									<th className={TH_CLASS} scope="col">
										{T.colKind}
									</th>
									<th className={`${TH_CLASS} text-right`} scope="col">
										{T.colAmount}
									</th>
									<th className={TH_CLASS} scope="col">
										{T.colStatus}
									</th>
								</tr>
							</thead>
							<tbody>
								{!datesValid ? (
									<tr>
										<td colSpan={COLUMNS}>
											<p
												className="m-0 py-6 text-center text-sm text-danger-700"
												role="alert"
											>
												{T.dateInvalid}
											</p>
										</td>
									</tr>
								) : loading ? (
									<BuyerInvoiceSkeletonRows />
								) : failed ? (
									<tr>
										<td colSpan={COLUMNS}>
											<ErrorBody onRetry={() => void refresh()} />
										</td>
									</tr>
								) : records.length === 0 ? (
									<tr>
										<td colSpan={COLUMNS}>
											<EmptyBody
												hasFilters={hasFilters}
												onClear={() => router.replace(pathname)}
											/>
										</td>
									</tr>
								) : (
									records.map((item) => (
										<DocumentRow item={item} key={item.summary.documentId} />
									))
								)}
							</tbody>
						</table>
					</div>

					<ul className="m-0 flex list-none flex-col gap-[var(--hkui-space-3)] p-0 md:hidden">
						{!datesValid ? (
							<li className="p-4 text-sm text-danger-700" role="alert">
								{T.dateInvalid}
							</li>
						) : loading ? (
							<BuyerInvoiceSkeletonCards />
						) : failed ? (
							<li>
								<ErrorBody onRetry={() => void refresh()} />
							</li>
						) : records.length === 0 ? (
							<li>
								<EmptyBody
									hasFilters={hasFilters}
									onClear={() => router.replace(pathname)}
								/>
							</li>
						) : (
							records.map((item) => (
								<DocumentCard item={item} key={item.summary.documentId} />
							))
						)}
					</ul>
				</section>

				<Pagination
					current={page}
					onPageChange={(next) => setParams({ page: String(next) })}
					total={totalPages}
				/>
			</SellerPageShell>
		</div>
	);
}

const TH_CLASS =
	"px-3 py-2.5 text-xs font-bold tracking-wide text-foreground-soft whitespace-nowrap";
const TD_CLASS = "px-3 py-3 align-middle text-hk-body";

function dash(value: string): string {
	return value || "—";
}

function ErrorBody({ onRetry }: { onRetry: () => void }) {
	return (
		<div
			className="flex flex-col items-center gap-3 py-8 text-center"
			role="alert"
		>
			<p className="m-0 text-sm text-foreground-soft">{T.errorBody}</p>
			<Button onClick={onRetry} size="lg" variant="bordered">
				{T.retry}
			</Button>
		</div>
	);
}

function EmptyBody({
	hasFilters,
	onClear,
}: {
	hasFilters: boolean;
	onClear: () => void;
}) {
	return (
		<div className="flex flex-col items-center gap-3 py-8 text-center">
			<AccountEmptyStateIcon variant="orders" />
			<strong className="text-base font-semibold">
				{hasFilters ? T.filteredEmptyTitle : T.emptyTitle}
			</strong>
			<p className="m-0 text-sm text-foreground-soft">
				{hasFilters ? T.filteredEmptyBody : T.emptyBody}
			</p>
			{hasFilters ? (
				<Button onClick={onClear} size="lg" variant="bordered">
					{T.clearFilters}
				</Button>
			) : null}
		</div>
	);
}

function DocumentRow({ item }: { item: BuyerInvoiceDocumentItem }) {
	const { summary } = item;
	const status = foldInvoiceDocumentStatus(summary.status);
	return (
		<tr className="border-b border-divider last:border-b-0">
			<td className={`${TD_CLASS} tabular-nums whitespace-nowrap`}>
				{dash(formatTaipeiDate(summary.issuedAt))}
			</td>
			<td className={TD_CLASS}>
				<Link
					className="font-semibold tabular-nums underline"
					href={detailHref(summary.documentId)}
				>
					{summary.invoiceNumber || T.viewDetail}
				</Link>
			</td>
			<td className={TD_CLASS}>{dash(item.issuerName)}</td>
			<td className={TD_CLASS}>
				<Chip size="sm" variant="flat">
					{kindLabel(summary.documentKind)}
				</Chip>
			</td>
			<td className={`${TD_CLASS} text-right font-semibold tabular-nums`}>
				{dash(formatInvoiceAmount(summary.totalAmount))}
			</td>
			<td className={TD_CLASS}>
				<Chip color={status.tone} size="sm" variant="flat">
					{status.label}
				</Chip>
			</td>
		</tr>
	);
}

function DocumentCard({ item }: { item: BuyerInvoiceDocumentItem }) {
	const { summary } = item;
	const status = foldInvoiceDocumentStatus(summary.status);
	return (
		<li className="border-b border-divider p-4 last:border-b-0">
			<div className="flex flex-col gap-2">
				<span className="flex items-center justify-between gap-2">
					<span className="text-xs text-foreground-soft tabular-nums">
						{dash(formatTaipeiDate(summary.issuedAt))}
					</span>
					<Chip color={status.tone} size="sm" variant="flat">
						{status.label}
					</Chip>
				</span>
				<Link
					className="text-base font-semibold tabular-nums underline"
					href={detailHref(summary.documentId)}
				>
					{summary.invoiceNumber || T.viewDetail}
				</Link>
				<span className="flex items-center justify-between gap-2 text-sm">
					<span className="text-hk-muted">{T.colIssuer}</span>
					<span className="min-w-0 truncate text-hk-body">
						{dash(item.issuerName)}
					</span>
				</span>
				<span className="flex items-center justify-between gap-2 text-sm">
					<Chip size="sm" variant="flat">
						{kindLabel(summary.documentKind)}
					</Chip>
					<span className="font-semibold text-hk-body tabular-nums">
						{dash(formatInvoiceAmount(summary.totalAmount))}
					</span>
				</span>
			</div>
		</li>
	);
}

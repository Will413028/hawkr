"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	OrderStatus,
	type SellerOrderListItem,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import type {
	GetMyOnboardingResponse,
	PaymentAccount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import {
	formatOrderMoney,
	orderStatusText,
} from "@/features/orders/components/orderPresentation";
import { SellerCertGate } from "@/features/seller-center";
import {
	SellerMobileDisclosureIcon,
	SellerMobileDisclosureList,
} from "@/features/seller-center/components/SellerMobileDisclosureList";
import { formatTaipeiDate as formatTxnDate } from "@/lib/date/taipei";
import { useSellerOrderList } from "@/lib/hooks/useSellerOrders";
import { useUiText } from "@/lib/i18n/ui-text";
import { CERT_PAGE_HREF, useCertGate } from "@/lib/seller/cert-gate";
import { paymentAccountTask } from "@/lib/seller/onboarding-summary";
import {
	paymentAccountCopy,
	paymentAccountTone,
} from "@/lib/seller/payment-account";
import { walletShowsTransactions } from "@/lib/seller/wallet-transactions";

const COMPLETED_STATUSES = [OrderStatus.COMPLETED];

export default function WalletClient() {
	const cert = useCertGate();
	const paymentAccount = cert.paymentAccount;
	const fullyApproved = walletShowsTransactions(cert.seller, cert.onboarding);
	const transactions = useSellerOrderList(
		{ statuses: COMPLETED_STATUSES },
		{ enabled: fullyApproved },
	);
	const walletReady =
		!cert.loading && (!fullyApproved || !transactions.loading);

	return (
		<SellerPageShell
			className="seller-wallet"
			title="錢包與認證"
			subtitle="通過平台審核、完成收款帳戶設定後即可正式收款。身分與銀行資料由金流商收集，平台不經手；金流商可能另外要求補件，請留意通知與此頁狀態。"
		>
			{walletReady ? (
				<span data-hk-page-content-ready="seller-wallet" hidden />
			) : null}
			{cert.loading ? (
				<div className="min-h-[420px]" aria-hidden="true" />
			) : (
				<>
					{cert.paymentAccountCompleted ? null : paymentAccount ? (
						<StatusPanel
							account={paymentAccount}
							onboarding={cert.onboarding}
						/>
					) : (
						<SellerCertGate
							application={cert.application}
							platformReviewCompleted={cert.platformReviewCompleted}
							paymentAccount={paymentAccount}
							onboarding={cert.onboarding}
							subject="啟用錢包與收款"
						/>
					)}
					{cert.approved && <AccountCertSection />}
					{fullyApproved && (
						<TransactionList
							orders={transactions.loading ? null : transactions.orders}
							error={transactions.error !== null}
							onRetry={() => void transactions.retry()}
						/>
					)}
				</>
			)}
		</SellerPageShell>
	);
}

function StatusPanel({
	account,
	onboarding,
}: {
	account: PaymentAccount;
	onboarding: GetMyOnboardingResponse | null;
}) {
	const ut = useUiText();
	const copy = paymentAccountCopy(ut, account);
	const sentence = paymentAccountTask(onboarding)?.status?.message;
	const tone = paymentAccountTone(account.status);
	const alert = tone === "warning" || tone === "danger";
	return (
		<section
			className={
				alert
					? "seller-wallet__panel seller-wallet__panel--alert"
					: "seller-wallet__panel"
			}
		>
			<span aria-hidden="true" className="seller-wallet__panel-emoji">
				{alert ? <StatusAlertIcon /> : <StatusClockIcon />}
			</span>
			{copy.badge ? <h2>{copy.badge}</h2> : null}
			{sentence ? <p>{sentence}</p> : null}
			<Button href={CERT_PAGE_HREF} variant="bordered" size="sm">
				前往商家認證
			</Button>
		</section>
	);
}

function TransactionList({
	orders,
	error,
	onRetry,
}: {
	orders: SellerOrderListItem[] | null;
	error: boolean;
	onRetry: () => void;
}) {
	const t = useTranslations("sellerOrders");
	const tError = useTranslations("errors.wallet");
	const ut = useUiText();
	return (
		<section className="seller-wallet__txns" aria-label="交易明細">
			<header className="seller-wallet__txns-head">
				<h2>交易明細</h2>
				<Link className="seller-wallet__txns-all" href="/seller-center/orders">
					查看全部訂單
				</Link>
			</header>
			{orders === null && !error ? (
				<div className="min-h-[320px]" aria-hidden="true" />
			) : error ? (
				<div className="seller-wallet__txns-empty">
					<p>{tError("transactionsLoadFailed")}</p>
					<Button
						size="sm"
						variant="bordered"
						color="default"
						onClick={onRetry}
					>
						{t("retry")}
					</Button>
				</div>
			) : orders && orders.length > 0 ? (
				<>
					<ul className="seller-wallet__txn-list seller-mobile-disclosure-desktop">
						{orders.map((order) => (
							<TransactionRow key={order.orderNo} order={order} />
						))}
					</ul>
					<SellerMobileDisclosureList
						items={orders}
						getKey={transactionKey}
						ariaLabel="手機版交易明細"
						getSummary={(order) => ({
							label: `交易 ${order.orderNo}`,
							leading: <SellerMobileDisclosureIcon name="wallet" />,
							title: transactionTitle(order),
							meta: formatOrderMoney(order.payableAmount),
							status: orderStatusText(ut, order.status),
						})}
						renderDetails={(order) => {
							const dateLabel = formatOrderDate(order);
							return (
								<>
									<div className="seller-mobile-disclosure__body">
										<div className="seller-mobile-disclosure__detail-row">
											<span>訂單編號</span>
											<strong>{order.orderNo}</strong>
										</div>
										{dateLabel ? (
											<div className="seller-mobile-disclosure__detail-row">
												<span>{t("columns.placedAt")}</span>
												<span>{dateLabel}</span>
											</div>
										) : null}
										<div className="seller-mobile-disclosure__detail-row">
											<span>交易金額</span>
											<strong>{formatOrderMoney(order.payableAmount)}</strong>
										</div>
									</div>
									<div className="seller-mobile-disclosure__actions">
										<Link
											className="seller-wallet__txns-all"
											href={`/seller-center/orders/${encodeURIComponent(order.orderNo)}`}
										>
											查看訂單
										</Link>
									</div>
								</>
							);
						}}
					/>
				</>
			) : (
				<p className="seller-wallet__txns-empty">目前還沒有交易成功的訂單。</p>
			)}
		</section>
	);
}

function transactionKey(order: SellerOrderListItem) {
	return order.orderNo;
}

function transactionTitle(order: SellerOrderListItem) {
	const firstLine = order.lines[0];
	return firstLine
		? order.lines.length > 1
			? `${firstLine.productTitle} 等 ${order.lines.length} 項商品`
			: firstLine.productTitle
		: `訂單 ${order.orderNo}`;
}

function formatOrderDate(order: SellerOrderListItem) {
	return order.placedAt
		? formatTxnDate(timestampDate(order.placedAt).getTime())
		: "";
}

function TransactionRow({ order }: { order: SellerOrderListItem }) {
	const ut = useUiText();
	const title = transactionTitle(order);
	const dateLabel = formatOrderDate(order);

	return (
		<li>
			<Link
				className="seller-wallet__txn"
				href={`/seller-center/orders/${encodeURIComponent(order.orderNo)}`}
			>
				<div className="seller-wallet__txn-meta">
					<strong>{title}</strong>
					<span>
						訂單編號 {order.orderNo}
						{dateLabel ? ` · ${dateLabel}` : ""}
					</span>
				</div>
				<div className="seller-wallet__txn-amount">
					<strong>{formatOrderMoney(order.payableAmount)}</strong>
					<span>{orderStatusText(ut, order.status)}</span>
				</div>
			</Link>
		</li>
	);
}

function StatusAlertIcon() {
	return <AppIcon name="danger" />;
}

function StatusClockIcon() {
	return <AppIcon name="clock" />;
}

function AccountCertSection() {
	const t = useTranslations("sellerCenter.wallet");
	const [certOpen, setCertOpen] = React.useState(false);

	return (
		<section className="seller-wallet__section" aria-label="帳戶與認證">
			<h2 className="seller-wallet__section-title">帳戶與認證</h2>
			<button
				type="button"
				className="seller-wallet__acct-row"
				aria-expanded={certOpen}
				onClick={() => setCertOpen((o) => !o)}
			>
				<span className="seller-wallet__acct-row-main">
					<strong>商家認證</strong>
					<span>平台審核與收款帳戶</span>
				</span>
				<span
					className="seller-wallet__acct-row-icon is-ok"
					role="img"
					aria-label="已通過"
				>
					<CertBadgeIcon />
				</span>
				<span
					className={`seller-wallet__acct-row-chev ${certOpen ? "is-open" : ""}`}
					aria-hidden="true"
				>
					<AppIcon name="chevron-right" size={18} />
				</span>
			</button>
			{certOpen && (
				<div className="seller-wallet__acct-expand">
					<div className="seller-wallet__cert-passed-meta" role="status">
						<strong>商家認證已通過</strong>
						<span>{t("certPassedDetail")}</span>
					</div>
				</div>
			)}
		</section>
	);
}

function CertBadgeIcon() {
	return <AppIcon name="shield" />;
}

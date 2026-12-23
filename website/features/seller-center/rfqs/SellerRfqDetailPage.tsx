"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { errorText } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import {
	type GetSellerPublicationResponse,
	SellerResponseStatus,
	WriteClosedReason,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	procurementSellerResponseStatusSellerBanner,
	procurementWriteClosedReasonSellerBanner,
	procurementWriteClosedReasonSellerBannerOpenQuote,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { TruckSpinner } from "@/components/shared/TruckSpinner";
import Button from "@/components/ui/Button";
import { unitLabel } from "@/features/procurement-assistant/unit-label";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useSellerRfq, useSellerRfqCommands } from "@/lib/hooks/useSellerRfqs";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { useNotificationToast } from "@/lib/notifications/toast-context";
import { useStoreCurrency } from "@/lib/seller-data/useStoreCurrency";
import BuyerRequestCard from "./BuyerRequestCard";
import CloseDialog from "./CloseDialog";
import { isUnknownOutcome } from "./outcome";
import { itemTitle } from "./presentation";
import QuoteForm from "./QuoteForm";
import QuoteSummary from "./QuoteSummary";
import {
	rfqActions,
	rfqStatus,
	rfqStatusText,
	versionNumber,
} from "./rfqModel";

type Closing = "withdraw" | "decline" | null;

export default function SellerRfqDetailPage({
	publicationId,
}: {
	publicationId: string;
}) {
	const t = useTranslations("sellerRfqs");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const toast = useNotificationToast();
	const query = useSellerRfq(publicationId);
	const currency = useStoreCurrency();
	const { withdraw, decline } = useSellerRfqCommands();
	const [editing, setEditing] = React.useState(false);
	const [notice, setNotice] = React.useState("");
	const [closing, setClosing] = React.useState<Closing>(null);
	const [closingMessage, setClosingMessage] = React.useState("");

	const reload = async (): Promise<GetSellerPublicationResponse> => {
		const result = await query.refetch({ throwOnError: true });
		if (!result.data) throw new Error("publication reload returned nothing");
		return result.data;
	};

	const back = <Link href="/seller-center/rfqs">{`← ${t("title")}`}</Link>;
	const detail = query.data;
	const rfq = detail?.sellerFacingPayload;

	if (!detail || !rfq) {
		return (
			<SellerPageShell title={t("title")} eyebrow={back}>
				{query.isError ? (
					<div className="flex flex-wrap items-center gap-3" role="alert">
						<p className="m-0 text-sm text-danger-700">
							{errorText(query.error, defaults)}
						</p>
						<Button
							variant="bordered"
							color="default"
							onClick={() => void query.refetch()}
						>
							{t("retry")}
						</Button>
					</div>
				) : (
					<div role="status">
						<TruckSpinner size={24} label={t("loading")} />
					</div>
				)}
			</SellerPageShell>
		);
	}

	const latest = detail.latestResponse;
	const state = {
		acceptance: detail.acceptance,
		writeClosedReason: detail.writeClosedReason,
		latestStatus: latest?.status,
	};
	const actions = rfqActions(state);
	const unit = unitLabel(ut, rfq.unit);
	const validUntil = latest?.quote?.validUntilTime
		? formatTaipeiDateTime(timestampDate(latest.quote.validUntilTime))
		: "";
	const version = versionNumber(latest?.sellerResponseVersion);
	const showForm = actions.quote !== null && (editing || !latest);
	const banner = bannerText();

	function bannerText(): string | undefined {
		if (detail?.acceptance) return t("wonBanner");
		const reason = detail?.writeClosedReason ?? WriteClosedReason.UNSPECIFIED;
		if (
			reason === WriteClosedReason.DEADLINE_PASSED &&
			latest?.status === SellerResponseStatus.ACTIVE
		) {
			return optionalText(
				ut,
				procurementWriteClosedReasonSellerBannerOpenQuote(reason, {
					time: validUntil,
				}),
			);
		}
		if (reason !== WriteClosedReason.UNSPECIFIED) {
			return optionalText(ut, procurementWriteClosedReasonSellerBanner(reason));
		}
		if (!latest) return undefined;
		return optionalText(
			ut,
			procurementSellerResponseStatusSellerBanner(latest.status, {
				time: validUntil,
			}),
		);
	}

	const openClosing = (kind: Closing) => {
		setClosingMessage("");
		setClosing(kind);
	};

	const confirmClosing = async () => {
		setClosingMessage("");
		try {
			if (closing === "withdraw") {
				await withdraw.mutateAsync({
					publicationId,
					sellerResponseId: latest?.sellerResponseId ?? "",
					expectedSellerResponseVersion: latest?.sellerResponseVersion ?? "",
				});
			} else {
				await decline.mutateAsync({ publicationId });
			}
		} catch (error) {
			const failure = submitError(error, defaults);
			if (failure.kind === "conflict") {
				setClosingMessage(t("closeConflict"));
			} else {
				setClosingMessage(failure.message ?? "");
			}
			if (!isUnknownOutcome(error)) await query.refetch();
			return;
		}
		toast.show({
			title: closing === "withdraw" ? t("withdrawn") : t("declined"),
		});
		setClosing(null);
		setEditing(false);
		setNotice("");
	};

	const noticeLine = notice ? (
		<p className="m-0 text-sm text-danger-700" role="alert">
			{notice}
		</p>
	) : null;

	return (
		<SellerPageShell
			title={itemTitle(rfq)}
			eyebrow={back}
			actions={
				<span className="seller-orders__status" data-testid="rfq-status">
					{rfqStatusText(ut, t, rfqStatus(state))}
				</span>
			}
		>
			{banner ? (
				<div
					className="seller-orders__card flex flex-wrap items-center gap-3 p-4 text-sm"
					role="status"
					data-testid="rfq-banner"
				>
					<span>{banner}</span>
					{latest && version > BigInt(1) ? (
						<span className="text-hk-muted">
							{t("version", { n: version.toString() })}
						</span>
					) : null}
					{detail.acceptance ? (
						<>
							<span className="text-hk-muted">
								{t("acceptedVersion", {
									n: detail.acceptance.sellerResponseVersion,
								})}
							</span>
							<Link
								href={`/seller-center/orders?focus=${encodeURIComponent(detail.acceptance.orderNo)}`}
							>
								{t("viewOrder")}
							</Link>
						</>
					) : null}
				</div>
			) : null}
			<div className="grid items-start gap-4 lg:grid-cols-2">
				<BuyerRequestCard rfq={rfq} />
				{showForm || latest || actions.decline ? (
					<section
						className="seller-orders__card flex flex-col gap-3 p-4"
						aria-label={t("quoteTitle")}
					>
						<h2 className="m-0 text-base font-bold">{t("quoteTitle")}</h2>
						{noticeLine}
						{showForm ? (
							currency.data ? (
								<QuoteForm
									detail={detail}
									currency={currency.data}
									unit={unit}
									itemName={itemTitle(rfq)}
									revising={latest?.status === SellerResponseStatus.ACTIVE}
									reload={reload}
									onHold={() => setEditing(true)}
									onSent={() => setEditing(false)}
									onNotice={setNotice}
									onCancel={
										latest
											? () => {
													setEditing(false);
													setNotice("");
												}
											: undefined
									}
								/>
							) : currency.isError ? (
								<div className="flex flex-wrap items-center gap-3" role="alert">
									<p className="m-0 text-sm text-danger-700">
										{errorText(currency.error, defaults)}
									</p>
									<Button
										variant="bordered"
										color="default"
										onClick={() => void currency.refetch()}
									>
										{t("retry")}
									</Button>
								</div>
							) : (
								<div role="status">
									<TruckSpinner size={24} label={t("loading")} />
								</div>
							)
						) : latest ? (
							<QuoteSummary response={latest} unit={unit} />
						) : null}
						<div className="flex flex-wrap justify-end gap-2">
							{actions.decline ? (
								<Button
									type="button"
									variant="bordered"
									color="default"
									onClick={() => openClosing("decline")}
								>
									{t("decline")}
								</Button>
							) : null}
							{actions.withdraw ? (
								<Button
									type="button"
									variant="bordered"
									color="default"
									onClick={() => openClosing("withdraw")}
								>
									{t("withdraw")}
								</Button>
							) : null}
							{!showForm && latest && actions.quote ? (
								<Button
									type="button"
									onClick={() => {
										setNotice("");
										setEditing(true);
									}}
								>
									{actions.quote === "revise" ? t("revise") : t("requote")}
								</Button>
							) : null}
						</div>
					</section>
				) : (
					noticeLine
				)}
			</div>
			{closing ? (
				<CloseDialog
					title={closing === "withdraw" ? t("withdraw") : t("decline")}
					body={
						closing === "withdraw" ? t("confirmWithdraw") : t("confirmDecline")
					}
					message={closingMessage}
					pending={withdraw.isPending || decline.isPending}
					onConfirm={() => void confirmClosing()}
					onClose={() => setClosing(null)}
				/>
			) : null}
		</SellerPageShell>
	);
}

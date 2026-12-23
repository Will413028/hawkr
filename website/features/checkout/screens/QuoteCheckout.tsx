"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { errorText } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import {
	type PreviewQuoteCheckoutResponse,
	QuoteAcceptability,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { countyByCode, formatAddress, townByCode } from "@hawkr/twaddr/lookup";
import {
	commonUnknown,
	procurementQuoteAcceptability,
} from "@hawkr/ui-text/keys";
import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { AddressPickerSheet } from "@/components/shared/AddressPickerSheet";
import Button from "@/components/ui/Button";
import { formatOrderMoney } from "@/features/orders/components/orderPresentation";
import { assistantQuotesPath } from "@/features/procurement-assistant/routes";
import { unitLabel } from "@/features/procurement-assistant/unit-label";
import { addressText } from "@/lib/addresses/repo";
import { setPendingPurchase } from "@/lib/analytics/purchase-store";
import {
	clearAttempt,
	idempotencyKeyFor,
	readAttempt,
} from "@/lib/checkout/attempt";
import { checkoutFailure } from "@/lib/checkout/failure";
import {
	type PayOutcome,
	payOrders,
	type StripeHandle,
} from "@/lib/checkout/pay";
import { readPlacedCheckout, writePlacedCheckout } from "@/lib/checkout/placed";
import { destinationOf } from "@/lib/checkout/request";
import { buyerProcurementClient } from "@/lib/connect/procurement";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useAddresses } from "@/lib/hooks/useAddresses";
import { useRefreshBuyerOrders } from "@/lib/hooks/useBuyerOrders";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import {
	optionalText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { minorNumber, minorUnitsOrZero } from "@/lib/money/minor-units";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { queryKeys } from "@/lib/query/keys";
import {
	Agreement,
	CheckoutFrame,
	CheckoutNotice,
	CheckoutSection,
	ErrorNotice,
	SellerLogo,
	SummaryCard,
	SummaryRow,
	UnfinishedPayment,
} from "../components/CheckoutSections";
import PaymentSection from "../components/PaymentSection";

interface Props {
	requestId: string;
	sellerResponseId: string;
	version: string;
	conversationId: string | null;
}

interface Failure {
	message: string;
	stopped: boolean;
	payOrderNo?: string;
}

const CORRECTABLE: readonly ErrorReason[] = [
	ErrorReason.RFQ_DESTINATION_MISMATCH,
];

export default function QuoteCheckout({
	requestId,
	sellerResponseId,
	version,
	conversationId,
}: Props) {
	const t = useTranslations("checkout");
	const ut = useUiText();
	const router = useObservedRouter("checkout");
	const identity = useQueryIdentity();
	const refreshOrders = useRefreshBuyerOrders();
	const addresses = useAddresses();
	const defaults = useDefaultErrorText();
	const defaultsRef = React.useRef(defaults);
	defaultsRef.current = defaults;
	const scope = `quote:${requestId}:${sellerResponseId}:${version}`;

	const [selectedId, setSelectedId] = React.useState<string | null>(null);
	const [pickerOpen, setPickerOpen] = React.useState(false);
	const [failure, setFailure] = React.useState<Failure | null>(null);
	const [submitting, setSubmitting] = React.useState(false);
	const [locked, setLocked] = React.useState<{
		orderNo: string;
		message?: string;
		unfinished: boolean;
	} | null>(null);
	const [handle, setHandle] = React.useState<StripeHandle | null>(null);
	const submittingRef = React.useRef(false);
	const [resumeOrderNo, setResumeOrderNo] = React.useState<string | null>();

	React.useEffect(() => {
		const placed = readPlacedCheckout();
		setResumeOrderNo(placed?.scope === scope ? placed.orderNo : null);
	}, [scope]);

	React.useEffect(() => {
		if (resumeOrderNo) {
			router.replace(`/orders/${encodeURIComponent(resumeOrderNo)}`);
		}
	}, [resumeOrderNo, router]);

	const query = useQuery({
		queryKey: queryKeys.checkout.quotePreview(identity, {
			requestId,
			sellerResponseId,
			version,
		}),
		queryFn: ({ signal }) =>
			buyerProcurementClient().previewQuoteCheckout(
				{
					requestId,
					sellerResponseId,
					expectedSellerResponseVersion: version,
				},
				{ signal },
			),
		enabled: !locked && resumeOrderNo === null,
		retry: false,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		gcTime: 0,
	});
	const quote: PreviewQuoteCheckoutResponse | undefined = query.data;

	const quotesHref = assistantQuotesPath(conversationId, requestId);
	const backToQuotes = (
		<Button href={quotesHref} variant="bordered" size="sm">
			{t("backToQuotes")}
		</Button>
	);

	if (query.error && !quote) {
		return (
			<CheckoutNotice message={errorText(query.error, defaults)} link={false}>
				{backToQuotes}
			</CheckoutNotice>
		);
	}
	if (!quote || (addresses.loading && addresses.addresses.length === 0)) {
		return <CheckoutNotice message={t("loading")} link={false} busy />;
	}

	const area = quote.deliveryArea;
	const eligible = addresses.addresses.filter(
		(address) =>
			address.administrativeArea === area?.administrativeArea &&
			address.locality === area?.locality,
	);
	const address =
		eligible.find((entry) => entry.id === selectedId) ??
		eligible.find((entry) => entry.isDefault) ??
		eligible[0];
	const areaName = area
		? townByCode(area.locality)
			? formatAddress(area.locality, "")
			: (countyByCode(area.administrativeArea)?.name ?? "")
		: "";
	const acceptable = quote.acceptability === QuoteAcceptability.ACCEPTABLE;
	const free = minorNumber(quote.totalAmount) === 0;
	const stopped = !acceptable || failure?.stopped === true;
	const canSubmit =
		!stopped &&
		!submitting &&
		!locked &&
		address !== undefined &&
		(free || (quote.paymentPublishableKey !== "" && handle !== null));
	const unit = unitLabel(ut, quote.unit);
	const unitPrice =
		quote.quantity > 0
			? (minorUnitsOrZero(quote.goodsAmount) * BigInt(2) +
					BigInt(quote.quantity)) /
				(BigInt(quote.quantity) * BigInt(2))
			: BigInt(0);

	const finish = (orderNo: string, outcome: PayOutcome) => {
		if (outcome.kind === "succeeded") {
			router.push(`/checkout/success?order=${encodeURIComponent(orderNo)}`);
		} else if (outcome.kind === "payment-page") {
			router.push(`/orders/${encodeURIComponent(orderNo)}`);
		} else {
			setLocked({ orderNo, message: outcome.message, unfinished: true });
		}
	};

	const accept = async () => {
		if (!address) return;
		if (!free && handle) {
			const submitted = await handle.elements.submit();
			if (submitted.error) {
				setFailure({
					message: submitted.error.message ?? "",
					stopped: false,
				});
				return;
			}
		}
		const content = {
			requestId,
			sellerResponseId,
			expectedSellerResponseVersion: quote.sellerResponseVersion,
			expectedSellerFacingHash: quote.sellerFacingPayloadHash,
			receiverName: address.receiverName,
			receiverPhone: address.receiverPhone,
			destination: destinationOf(address),
		};
		let accepted: Awaited<
			ReturnType<ReturnType<typeof buyerProcurementClient>["acceptSellerQuote"]>
		>;
		try {
			accepted = await buyerProcurementClient().acceptSellerQuote({
				...content,
				clientRequestId: idempotencyKeyFor(scope, content),
			});
		} catch (error) {
			const result = checkoutFailure(error);
			if (result.rejected) clearAttempt();
			setFailure({
				message: errorText(error, defaultsRef.current),
				stopped:
					result.rejected &&
					!(result.reason && CORRECTABLE.includes(result.reason)),
				payOrderNo:
					result.reason === ErrorReason.RFQ_CHECKOUT_ALREADY_ACTIVE
						? result.metadata.orderNo
						: undefined,
			});
			return;
		}
		const orderNo = accepted.orderNo;
		const unpaid = accepted.paymentDeadline !== undefined;
		setLocked({ orderNo, unfinished: false });
		setPendingPurchase([orderNo], quote.totalAmount?.currencyCode);
		writePlacedCheckout({ scope, orderNo });
		clearAttempt();
		void refreshOrders();
		if (!unpaid || !handle) {
			router.push(
				unpaid
					? `/orders/${encodeURIComponent(orderNo)}`
					: `/checkout/success?order=${encodeURIComponent(orderNo)}`,
			);
			return;
		}
		try {
			finish(orderNo, await payOrders(handle, [orderNo]));
		} catch (error) {
			setLocked({
				orderNo,
				message: errorText(error, defaultsRef.current),
				unfinished: true,
			});
		}
	};

	const submit = () => {
		if (submittingRef.current || !canSubmit) return;
		submittingRef.current = true;
		setSubmitting(true);
		setFailure(null);
		void accept().finally(() => {
			submittingRef.current = false;
			setSubmitting(false);
		});
	};

	return (
		<>
			<CheckoutFrame>
				<div className="flex flex-col gap-6">
					<CheckoutSection index={1} title={t("itemsSection")}>
						<div className="flex flex-col gap-2">
							<div className="flex items-center gap-3">
								<SellerLogo src={imageUri(quote.store?.logo, "avatar")} />
								<strong className="text-sm font-extrabold text-foreground">
									{t("quoteStore", { store: quote.store?.name ?? "" })}
								</strong>
							</div>
							<strong className="text-sm font-extrabold text-foreground">
								{quote.item}
							</strong>
							<span className="text-xs font-bold text-foreground-soft">
								{quote.spec}
							</span>
							<span className="text-xs font-bold text-foreground-soft">
								{`${quote.quantity} ${unit}`}
							</span>
							{unitPrice > BigInt(0) ? (
								<span className="text-xs font-bold text-foreground-soft">
									{t("quoteUnitPrice", {
										price: `NT$ ${unitPrice.toLocaleString("zh-TW")}`,
										unit,
									})}
								</span>
							) : null}
							<span className="text-xs font-bold text-foreground-soft">
								{t("quoteHandlingDays", { days: quote.handlingDays })}
							</span>
							{quote.validUntilTime ? (
								<span className="text-xs font-bold text-foreground-soft">
									{t("quoteValidUntil", {
										time: formatTaipeiDateTime(
											timestampDate(quote.validUntilTime),
										),
									})}
								</span>
							) : null}
						</div>
					</CheckoutSection>
					<CheckoutSection index={2} title={t("quoteRecipientSection")}>
						<div className="flex flex-col gap-3">
							{address ? (
								<div className="flex items-center gap-3 p-[12px_14px] bg-content2 border border-divider rounded-hkui-lg">
									<div className="flex-1 min-w-0 text-xs font-bold text-foreground">
										<strong className="block">{address.receiverName}</strong>
										<span className="text-foreground-soft">
											{address.receiverPhone} · {addressText(address)}
										</span>
									</div>
									<Button
										type="button"
										variant="bordered"
										size="sm"
										disabled={submitting || locked !== null}
										onClick={() => setPickerOpen(true)}
									>
										{t("changeAddress")}
									</Button>
								</div>
							) : (
								<Button
									href={`/account/addresses/new?${new URLSearchParams({
										county: area?.administrativeArea ?? "",
										town: area?.locality ?? "",
										redirect: `/checkout?${new URLSearchParams({
											request_id: requestId,
											seller_response_id: sellerResponseId,
											version,
										})}`,
									})}`}
									variant="bordered"
								>
									{t("addAreaAddress", { area: areaName })}
								</Button>
							)}
							<p className="m-0 text-xs text-foreground-soft">
								{t("areaOnly", { area: areaName })}
							</p>
							<p className="m-0 text-xs text-foreground-soft">
								{t("otherArea")}
							</p>
						</div>
					</CheckoutSection>
					<CheckoutSection index={3} title={t("paymentSection")}>
						<PaymentSection
							amount={quote.totalAmount}
							publishableKey={quote.paymentPublishableKey}
							onHandle={setHandle}
						/>
					</CheckoutSection>
				</div>
				<SummaryCard>
					<dl className="m-0 flex flex-col gap-2.5">
						<SummaryRow
							label={t("goodsAmount")}
							value={formatOrderMoney(quote.goodsAmount)}
						/>
						<SummaryRow
							label={t("shippingFee")}
							value={formatOrderMoney(quote.shippingAmount)}
						/>
						<SummaryRow
							label={t("tax")}
							value={formatOrderMoney(quote.taxAmount)}
						/>
						<SummaryRow
							label={t("payable")}
							value={formatOrderMoney(quote.totalAmount)}
							total
						/>
					</dl>
					{!acceptable ? (
						<ErrorNotice
							message={
								optionalText(
									ut,
									procurementQuoteAcceptability(quote.acceptability),
								) ?? ut(commonUnknown())
							}
						>
							{readAttempt(scope) ? (
								<Button href="/account/orders" variant="bordered" size="sm">
									{t("viewOrders")}
								</Button>
							) : null}
							{backToQuotes}
						</ErrorNotice>
					) : null}
					{failure ? (
						<ErrorNotice message={failure.message}>
							{failure.payOrderNo ? (
								<Button
									href={`/orders/${encodeURIComponent(failure.payOrderNo)}`}
									size="sm"
								>
									{t("goPay")}
								</Button>
							) : null}
							{failure.stopped ? backToQuotes : null}
						</ErrorNotice>
					) : null}
					{locked?.unfinished ? (
						<UnfinishedPayment
							orderNo={locked.orderNo}
							message={locked.message}
						/>
					) : (
						<Button
							type="button"
							size="lg"
							fullWidth
							className="scroll-mb-24"
							disabled={!canSubmit}
							isLoading={submitting}
							loadingLabel={t("placing")}
							onClick={submit}
						>
							{free ? t("place") : t("placeAndPay")}
						</Button>
					)}
					<Agreement />
				</SummaryCard>
			</CheckoutFrame>
			<AddressPickerSheet
				open={pickerOpen}
				addresses={eligible}
				selectedId={address?.id ?? null}
				loading={addresses.loading}
				returnPath={`/checkout?${new URLSearchParams({
					request_id: requestId,
					seller_response_id: sellerResponseId,
					version,
				})}`}
				newAddressArea={area}
				onSelect={setSelectedId}
				onClose={() => setPickerOpen(false)}
			/>
		</>
	);
}

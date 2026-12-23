"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import type { PreviewCheckoutResponse } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { formatOrderMoney } from "@/features/orders/components/orderPresentation";
import { addressText } from "@/lib/addresses/repo";
import {
	trackAddPaymentInfo,
	trackBeginCheckout,
} from "@/lib/analytics/events";
import { cartLinesCurrency } from "@/lib/analytics/items";
import { setPendingPurchase } from "@/lib/analytics/purchase-store";
import type { CartLine } from "@/lib/cart";
import {
	clearAttempt,
	idempotencyKeyFor,
	readAttempt,
} from "@/lib/checkout/attempt";
import {
	CHECKOUT_DRAFT_STORAGE_KEY,
	type CheckoutDraft,
	type CheckoutRecipient,
	clearCheckoutDraft,
	draftSkuIds,
	readCheckoutDraft,
	writeCheckoutDraft,
} from "@/lib/checkout/draft";
import { checkoutFailure } from "@/lib/checkout/failure";
import {
	type PayOutcome,
	payOrders,
	type StripeHandle,
} from "@/lib/checkout/pay";
import {
	clearPlacedCheckout,
	readPlacedCheckout,
	writePlacedCheckout,
} from "@/lib/checkout/placed";
import {
	confirmContent,
	draftLines,
	fingerprintable,
	previewRequest,
} from "@/lib/checkout/request";
import { orderingAppClient } from "@/lib/connect/ordering";
import { useBFCacheReset } from "@/lib/hooks/useBFCacheReset";
import { useRefreshBuyerOrders } from "@/lib/hooks/useBuyerOrders";
import { EMPTY_SKU_IDS, useCart } from "@/lib/hooks/useCart";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { minorNumber } from "@/lib/money/minor-units";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { queryKeys } from "@/lib/query/keys";
import {
	Agreement,
	CheckoutFrame,
	CheckoutNotice,
	CheckoutSection,
	ErrorNotice,
	LockedCard,
	SummaryCard,
	SummaryRow,
	UnfinishedPayment,
} from "../components/CheckoutSections";
import CheckoutStoreBlock, {
	CheckoutDraftStoreBlock,
} from "../components/CheckoutStoreBlock";
import PaymentSection from "../components/PaymentSection";

type Notice = { message: string; voucher?: boolean; storeId?: string };

export default function CartCheckout() {
	const t = useTranslations("checkout");
	const commonText = useTranslations("common");
	const router = useObservedRouter("checkout");
	const identity = useQueryIdentity();
	const refreshOrders = useRefreshBuyerOrders();
	const defaults = useDefaultErrorText();
	const defaultsRef = React.useRef(defaults);
	defaultsRef.current = defaults;

	const [loaded, setLoaded] = React.useState(false);
	const [draft, setDraft] = React.useState<CheckoutDraft | null>(null);
	const skuIds = React.useMemo(
		() => (draft ? draftSkuIds(draft) : EMPTY_SKU_IDS),
		[draft],
	);
	const cart = useCart(skuIds);
	const [nonce, setNonce] = React.useState(0);
	const [notice, setNotice] = React.useState<Notice | null>(null);
	const [submitting, setSubmitting] = React.useState(false);
	const [locked, setLocked] = React.useState<{
		orderNo: string;
		message?: string;
		unfinished: boolean;
	} | null>(null);
	const [handle, setHandle] = React.useState<StripeHandle | null>(null);
	const submittingRef = React.useRef(false);
	const beganRef = React.useRef<number | null>(null);
	const priceRetriedRef = React.useRef(false);

	const [resumeOrderNo, setResumeOrderNo] = React.useState<string | null>(null);
	const restore = React.useCallback(() => {
		const stored = readCheckoutDraft();
		const placed = stored ? null : readPlacedCheckout();
		if (stored) clearPlacedCheckout();
		setResumeOrderNo(placed?.scope === "cart" ? placed.orderNo : null);
		setDraft(stored);
		setLoaded(true);
	}, []);

	React.useEffect(() => {
		restore();
	}, [restore]);

	React.useEffect(() => {
		if (resumeOrderNo) {
			router.replace(`/orders/${encodeURIComponent(resumeOrderNo)}`);
		}
	}, [resumeOrderNo, router]);

	useBFCacheReset(() => {
		submittingRef.current = false;
		setSubmitting(false);
		setLocked(null);
		setNotice(null);
		restore();
		setNonce((value) => value + 1);
	});

	React.useEffect(() => {
		const onStorage = (event: StorageEvent) => {
			if (event.key !== CHECKOUT_DRAFT_STORAGE_KEY) return;
			setDraft(event.newValue === null ? null : readCheckoutDraft());
		};
		window.addEventListener("storage", onStorage);
		return () => window.removeEventListener("storage", onStorage);
	}, []);

	const saveDraft = React.useCallback((next: CheckoutDraft) => {
		writeCheckoutDraft(next);
		setDraft(next);
	}, []);

	const lines = React.useMemo(
		() =>
			draft && cart.selectionPreviewReady
				? draftLines(draft, cart.items)
				: null,
		[draft, cart.items, cart.selectionPreviewReady],
	);
	const recipient = draft?.recipient;
	const request =
		draft && recipient && lines && !locked
			? previewRequest({ ...draft, recipient }, lines)
			: null;
	const requestKey = request ? JSON.stringify(fingerprintable(request)) : null;
	const lastRequestRef = React.useRef<{
		key: string;
		request: NonNullable<typeof request>;
	} | null>(null);
	if (request && requestKey) {
		lastRequestRef.current = { key: requestKey, request };
	}
	const current = lastRequestRef.current;

	const previewQuery = useQuery({
		queryKey: queryKeys.checkout.preview(identity, {
			request: current?.key ?? "",
			nonce,
		}),
		queryFn: ({ signal }) =>
			orderingAppClient().previewCheckout(current?.request ?? {}, { signal }),
		enabled: request !== null,
		placeholderData: keepPreviousData,
		retry: false,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		staleTime: Number.POSITIVE_INFINITY,
		gcTime: 0,
	});
	const preview = previewQuery.data;
	const previewReady =
		!previewQuery.isFetching &&
		!previewQuery.isPlaceholderData &&
		!previewQuery.error &&
		preview !== undefined;

	const dropShippingChoices = React.useCallback(() => {
		setDraft((value) => {
			if (!value) return value;
			const next = {
				...value,
				stores: value.stores.map((store) => ({
					...store,
					shippingOptionHandle: "",
				})),
			};
			writeCheckoutDraft(next);
			return next;
		});
	}, []);

	const recalculate = React.useCallback(() => {
		void cart.refresh();
		setNonce((value) => value + 1);
	}, [cart.refresh]);

	React.useEffect(() => {
		const failure = previewQuery.error;
		if (!failure) return;
		if (
			checkoutFailure(failure).reason !== ErrorReason.CHECKOUT_PRICE_CHANGED ||
			priceRetriedRef.current
		) {
			return;
		}
		priceRetriedRef.current = true;
		setNotice({ message: errorText(failure, defaultsRef.current) });
		dropShippingChoices();
		recalculate();
	}, [previewQuery.error, dropShippingChoices, recalculate]);

	React.useEffect(() => {
		if (!preview || !draft || !lines) return;
		if (beganRef.current === draft.createdAt) return;
		beganRef.current = draft.createdAt;
		trackBeginCheckout(
			lines,
			{
				value: minorNumber(preview.payableTotal),
				coupon: draft.voucher?.title,
			},
			cart.groups,
		);
	}, [preview, draft, lines, cart.groups]);

	if (
		!loaded ||
		resumeOrderNo ||
		(cart.loading && cart.items.length === 0 && !preview)
	) {
		return <CheckoutNotice message={t("loading")} link={false} busy />;
	}
	if (cart.error && cart.items.length === 0 && !preview) {
		return (
			<CheckoutNotice message={cart.error} link={false}>
				<Button
					type="button"
					variant="bordered"
					size="sm"
					onClick={() => void cart.refresh()}
				>
					{commonText("retry")}
				</Button>
			</CheckoutNotice>
		);
	}
	if (!draft) return <CheckoutNotice message={t("expired")} />;
	if (!recipient) {
		return <CheckoutNotice message={t("incompleteDeliveryDetails")} />;
	}
	const attempted = readAttempt(`cart:${draft.createdAt}`) !== null;
	const linesGone =
		cart.selectionPreviewReady && !draftLines(draft, cart.items);
	if (linesGone && !locked && !(attempted && preview)) {
		return attempted ? (
			<CheckoutNotice message={t("maybePlaced")}>
				<Button href="/account/orders" variant="bordered" size="sm">
					{t("viewOrders")}
				</Button>
			</CheckoutNotice>
		) : (
			<CheckoutNotice message={t("cartSyncing")} />
		);
	}

	const payable = previewReady ? preview.payableTotal : undefined;
	const free = payable !== undefined && minorNumber(payable) === 0;
	const canSubmit =
		previewReady &&
		!submitting &&
		!locked &&
		(free || (preview.paymentPublishableKey !== "" && handle !== null));
	const amount = (value: Parameters<typeof formatOrderMoney>[0]) =>
		previewReady ? formatOrderMoney(value) : t("calculating");

	const fail = (error: unknown) => {
		const failure = checkoutFailure(error);
		const message = errorText(error, defaultsRef.current);
		if (failure.rejected) clearAttempt();
		if (failure.reason === ErrorReason.CHECKOUT_PRICE_CHANGED) {
			dropShippingChoices();
			recalculate();
		} else if (
			failure.reason === ErrorReason.INSUFFICIENT_STOCK ||
			failure.reason === ErrorReason.OUT_OF_STOCK
		) {
			recalculate();
		}
		setNotice({
			message,
			voucher: failure.removeVoucher,
			storeId: failure.storeId,
		});
	};

	const finish = (orderNo: string, outcome: PayOutcome) => {
		if (outcome.kind === "succeeded") {
			router.push(`/checkout/success?order=${encodeURIComponent(orderNo)}`);
		} else if (outcome.kind === "payment-page") {
			router.push(`/orders/${encodeURIComponent(orderNo)}`);
		} else {
			setLocked({ orderNo, message: outcome.message, unfinished: true });
		}
	};

	const place = async (
		activeDraft: CheckoutDraft & { recipient: CheckoutRecipient },
		activePreview: PreviewCheckoutResponse,
		purchased: CartLine[],
	) => {
		if (!free && handle) {
			const submitted = await handle.elements.submit();
			if (submitted.error) {
				setNotice({ message: submitted.error.message ?? "" });
				return;
			}
		}
		const content = confirmContent(activeDraft, activePreview);
		let created: Awaited<
			ReturnType<ReturnType<typeof orderingAppClient>["confirmCheckout"]>
		>;
		try {
			created = await orderingAppClient().confirmCheckout({
				...content,
				idempotencyKey: idempotencyKeyFor(
					`cart:${activeDraft.createdAt}`,
					fingerprintable(content),
				),
			});
		} catch (error) {
			fail(error);
			return;
		}
		const orderNos = created.orders.map((order) => order.orderNo);
		const unpaid = created.orders
			.filter((order) => minorNumber(order.payableAmount) > 0)
			.map((order) => order.orderNo);
		const first = unpaid[0] ?? orderNos[0];
		setLocked({ orderNo: first, unfinished: false });
		setPendingPurchase(orderNos, cartLinesCurrency(purchased));
		trackAddPaymentInfo(
			purchased,
			{
				value: minorNumber(created.payableTotal),
				paymentType: "stripe",
				coupon: activeDraft.voucher?.title,
			},
			cart.groups,
		);
		writePlacedCheckout({ scope: "cart", orderNo: first });
		clearCheckoutDraft();
		clearAttempt();
		void cart.refresh();
		void refreshOrders();
		if (unpaid.length === 0 || !handle) {
			router.push(
				unpaid.length === 0
					? `/checkout/success?order=${encodeURIComponent(first)}`
					: `/orders/${encodeURIComponent(first)}`,
			);
			return;
		}
		try {
			finish(first, await payOrders(handle, unpaid));
		} catch (error) {
			setLocked({
				orderNo: first,
				message: errorText(error, defaultsRef.current),
				unfinished: true,
			});
		}
	};

	const submit = () => {
		if (submittingRef.current || !canSubmit || !preview) return;
		submittingRef.current = true;
		setSubmitting(true);
		setNotice(null);
		priceRetriedRef.current = false;
		void place({ ...draft, recipient }, preview, lines ?? []).finally(() => {
			submittingRef.current = false;
			setSubmitting(false);
		});
	};

	const previewError =
		previewQuery.error && !previewQuery.isFetching ? previewQuery.error : null;

	const previewStoreId = previewError
		? checkoutFailure(previewError).storeId
		: undefined;
	const blocked = [
		previewError && previewStoreId
			? {
					storeId: previewStoreId,
					message: errorText(previewError, defaults),
				}
			: null,
		notice?.storeId
			? { storeId: notice.storeId, message: notice.message }
			: null,
	].find(
		(entry) =>
			entry !== null &&
			draft.stores.some((store) => store.storeId === entry.storeId),
	);

	return (
		<CheckoutFrame>
			<div className="flex flex-col gap-6">
				<CheckoutSection index={1} title={t("itemsSection")}>
					{preview ? (
						preview.stores.map((store) => {
							const storeId = store.store?.id ?? "";
							return (
								<CheckoutStoreBlock
									key={storeId}
									store={store}
									note={draft.notes[storeId] ?? ""}
									error={
										blocked?.storeId === storeId ? blocked.message : undefined
									}
									locked={submitting || locked !== null}
									onNote={(note) =>
										saveDraft({
											...draft,
											notes: { ...draft.notes, [storeId]: note },
										})
									}
									onSelectShipping={(shippingOptionHandle) => {
										setNotice(null);
										saveDraft({
											...draft,
											stores: draft.stores.map((entry) =>
												entry.storeId === storeId
													? { ...entry, shippingOptionHandle }
													: entry,
											),
										});
									}}
								/>
							);
						})
					) : blocked ? (
						draft.stores.map((store) => (
							<CheckoutDraftStoreBlock
								key={store.storeId}
								store={store}
								lines={(lines ?? []).filter((line) =>
									store.skuIds.includes(line.skuId),
								)}
								error={
									blocked.storeId === store.storeId
										? blocked.message
										: undefined
								}
							/>
						))
					) : (
						<p className="m-0 text-xs text-foreground-soft">{t("loading")}</p>
					)}
				</CheckoutSection>
				<CheckoutSection index={2} title={t("recipientSection")}>
					<div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<LockedCard
							label={t("recipient")}
							value={recipient.name}
							detail={`${recipient.phone} · ${addressText(recipient)}`}
						/>
						<LockedCard
							label={t("voucher")}
							value={draft.voucher?.title ?? t("noVoucher")}
							detail={draft.voucher ? t("voucherApplied") : t("voucherChange")}
						/>
					</div>
				</CheckoutSection>
				<CheckoutSection index={3} title={t("paymentSection")}>
					<PaymentSection
						amount={preview?.payableTotal}
						publishableKey={preview?.paymentPublishableKey ?? ""}
						onHandle={setHandle}
					/>
				</CheckoutSection>
			</div>

			<SummaryCard>
				<dl className="m-0 flex flex-col gap-2.5">
					<SummaryRow
						label={t("subtotal")}
						value={amount(preview?.itemsSubtotal)}
					/>
					<SummaryRow
						label={t("shippingFee")}
						value={
							previewReady && minorNumber(preview.shippingFeeTotal) === 0
								? t("freeShipping")
								: amount(preview?.shippingFeeTotal)
						}
					/>
					{previewReady && minorNumber(preview.discountTotal) > 0 ? (
						<SummaryRow
							label={t("discount")}
							value={`-${formatOrderMoney(preview.discountTotal)}`}
						/>
					) : null}
					<SummaryRow label={t("payable")} value={amount(payable)} total />
				</dl>
				{preview ? (
					<p className="m-0 text-xs font-bold text-foreground-soft">
						{t("orderCount", { count: preview.stores.length })}
					</p>
				) : null}
				{previewError && !(previewStoreId && blocked) ? (
					<ErrorNotice message={errorText(previewError, defaults)}>
						{draft.voucher && checkoutFailure(previewError).removeVoucher ? (
							<Button
								type="button"
								variant="bordered"
								size="sm"
								onClick={() => saveDraft({ ...draft, voucher: undefined })}
							>
								{t("removeVoucher")}
							</Button>
						) : null}
						<Button
							type="button"
							variant="bordered"
							size="sm"
							onClick={recalculate}
						>
							{t("retryPreview")}
						</Button>
						<Button href="/cart" variant="bordered" size="sm">
							{t("backToCart")}
						</Button>
					</ErrorNotice>
				) : null}
				{notice && !(notice.storeId && blocked) ? (
					<ErrorNotice message={notice.message}>
						{notice.voucher && draft.voucher ? (
							<Button
								type="button"
								variant="bordered"
								size="sm"
								onClick={() => {
									setNotice(null);
									saveDraft({ ...draft, voucher: undefined });
								}}
							>
								{t("removeVoucher")}
							</Button>
						) : null}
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
						isLoading={submitting || previewQuery.isFetching}
						loadingLabel={submitting ? t("placing") : t("confirmingAmount")}
						onClick={submit}
					>
						{free ? t("place") : t("placeAndPay")}
					</Button>
				)}
				<Agreement />
			</SummaryCard>
		</CheckoutFrame>
	);
}

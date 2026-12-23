"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { Button } from "@/components/ui";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useUiText } from "@/lib/i18n/ui-text";
import styles from "@/styles/features/procurement-assistant/buyer-quote-compare.module.css";
import {
	type BuyerFacingSellerResponse,
	type BuyerQuoteFailure,
	type BuyerQuoteResult,
	formatTwdAmount,
	isAcceptableQuote,
	type QuoteShortlistTarget,
	quoteAcceptabilityLabel,
	roundedUnitPrice,
	SELLER_QUOTE_RESPONSE_TYPE_LABEL,
	shortVersionLabel,
	TAX_INCLUSION_BASIS_LABEL,
} from "./buyer-quote-contract";
import { unitLabel } from "./unit-label";

export interface BuyerQuoteComparisonProps {
	requestId: string;
	conversationId: string | null;
	responses: readonly BuyerFacingSellerResponse[];
	onToggleShortlist: (
		target: QuoteShortlistTarget,
		shortlisted: boolean,
	) => Promise<BuyerQuoteResult<boolean>>;
}

function responseKey(
	response: Pick<
		BuyerFacingSellerResponse,
		"sellerResponseId" | "sellerResponseVersion"
	>,
): string {
	return `${response.sellerResponseId}:${response.sellerResponseVersion}`;
}

function quoteTarget(
	response: BuyerFacingSellerResponse,
): QuoteShortlistTarget {
	return {
		sellerResponseId: response.sellerResponseId,
		sellerResponseVersion: response.sellerResponseVersion,
	};
}

const NOT_PROVIDED = "未提供";

function taipeiOrDash(raw: string): string {
	const text = formatTaipeiDateTime(raw);
	return text ? `${text}（Asia/Taipei）` : NOT_PROVIDED;
}

function useHandlingDaysText(): (handlingDays: string) => string {
	const t = useTranslations("procurementAssistant");
	return (handlingDays) =>
		handlingDays === ""
			? NOT_PROVIDED
			: t("quoteHandlingDaysValue", { days: Number(handlingDays) });
}

function useQuantityTexts() {
	const t = useTranslations("procurementAssistant");
	const ut = useUiText();
	return {
		unitPrice: (response: BuyerFacingSellerResponse) => {
			const price = roundedUnitPrice(
				response.quote.goodsAmount,
				response.quote.offeredQuantity,
			);
			return price
				? t("quoteUnitPrice", {
						price: formatTwdAmount(price),
						unit: unitLabel(ut, response.unit),
					})
				: NOT_PROVIDED;
		},
		offeredQuantity: (response: BuyerFacingSellerResponse) =>
			`${response.quote.offeredQuantity} ${unitLabel(ut, response.unit)}`,
	};
}

function QuoteDetail({ response }: { response: BuyerFacingSellerResponse }) {
	const { quote, seller } = response;
	const t = useTranslations("procurementAssistant");
	const handlingDaysText = useHandlingDaysText();
	const texts = useQuantityTexts();
	return (
		<dl className={styles.detail}>
			<div>
				<dt>回價類型</dt>
				<dd>{SELLER_QUOTE_RESPONSE_TYPE_LABEL[quote.responseType]}</dd>
			</div>
			<div>
				<dt>賣家身分</dt>
				<dd>
					{seller.storeCode
						? `${seller.partyType}｜店鋪代碼 ${seller.storeCode}`
						: seller.partyType}
				</dd>
			</div>
			<div>
				<dt>驗貨說明</dt>
				<dd>{quote.specNote || "無"}</dd>
			</div>
			<div>
				<dt>{t("quoteUnitPriceLabel")}</dt>
				<dd>{texts.unitPrice(response)}</dd>
			</div>
			<div>
				<dt>供貨量</dt>
				<dd>{texts.offeredQuantity(response)}</dd>
			</div>
			<div>
				<dt>貨款</dt>
				<dd>{formatTwdAmount(quote.goodsAmount)}</dd>
			</div>
			<div>
				<dt>運費</dt>
				<dd>{formatTwdAmount(quote.shippingAmount)}</dd>
			</div>
			<div>
				<dt>稅額</dt>
				<dd>{formatTwdAmount(quote.taxAmount)}</dd>
			</div>
			<div>
				<dt>稅務口徑</dt>
				<dd>{TAX_INCLUSION_BASIS_LABEL[quote.taxInclusionBasis]}</dd>
			</div>
			<div>
				<dt>總額</dt>
				<dd>{`${formatTwdAmount(quote.totalAmount)} ${quote.currency}`}</dd>
			</div>
			<div>
				<dt>{t("quoteHandlingDays")}</dt>
				<dd>{handlingDaysText(quote.handlingDays)}</dd>
			</div>
			<div>
				<dt>承諾到貨</dt>
				<dd>{taipeiOrDash(quote.promisedDeliveryAt)}</dd>
			</div>
			<div>
				<dt>有效至</dt>
				<dd>{taipeiOrDash(quote.validUntil)}</dd>
			</div>
			<div>
				<dt>條件備註</dt>
				<dd>{quote.termsNote || "無"}</dd>
			</div>
			<div>
				<dt>差異揭露</dt>
				<dd>{quote.deviationDisclosure || "無"}</dd>
			</div>
			<div>
				<dt>版本內容雜湊</dt>
				<dd className={styles.hash}>{response.payloadHash}</dd>
			</div>
		</dl>
	);
}

export default function BuyerQuoteComparison({
	requestId,
	conversationId,
	responses,
	onToggleShortlist,
}: BuyerQuoteComparisonProps) {
	const t = useTranslations("procurementAssistant");
	const handlingDaysText = useHandlingDaysText();
	const ut = useUiText();
	const [expanded, setExpanded] = React.useState<string | null>(null);
	const [shortlistError, setShortlistError] =
		React.useState<BuyerQuoteFailure | null>(null);
	const [pendingShortlist, setPendingShortlist] = React.useState<string | null>(
		null,
	);
	const texts = useQuantityTexts();

	const toggleShortlist = React.useCallback(
		async (response: BuyerFacingSellerResponse) => {
			const key = responseKey(response);
			setPendingShortlist(key);
			setShortlistError(null);
			const result = await onToggleShortlist(
				quoteTarget(response),
				!response.shortlisted,
			);
			setPendingShortlist(null);
			if (!result.ok) setShortlistError(result.error);
		},
		[onToggleShortlist],
	);

	return (
		<section className={styles.panel} aria-labelledby="buyer-quote-compare">
			<header className={styles.header}>
				<h2 id="buyer-quote-compare">{`收到 ${responses.length} 份正式回價`}</h2>
				<p>
					{
						"每一份都是賣家各自送出的不可變版本。你接受的是指定的那一個版本，不是這家賣家的最新報價。"
					}
				</p>
			</header>

			{shortlistError ? (
				<div className={styles.notice} data-tone="warning" role="alert">
					<AppIcon name="warning" size={18} aria-hidden="true" />
					<div>
						<strong>比較清單沒有更新</strong>
						<p>{shortlistError.detail}</p>
					</div>
				</div>
			) : null}

			{responses.length === 0 ? (
				<p className={styles.empty}>
					{
						"目前還沒有收到正式回價。已發布不代表賣家已經看到或已經報價，收到之後這裡會列出可以比較的版本。"
					}
				</p>
			) : (
				<div className={styles.tableWrap}>
					<table className={styles.table}>
						<caption className={styles.caption}>
							{"賣家正式回價比較。不可接受的版本仍保留在清單中供查閱。"}
						</caption>
						<thead>
							<tr>
								<th scope="col">賣家與版本</th>
								<th scope="col">{t("quoteUnitPriceLabel")}</th>
								<th scope="col">供貨量</th>
								<th scope="col">總額</th>
								<th scope="col">{t("quoteHandlingDays")}</th>
								<th scope="col">有效至</th>
								<th scope="col">可接受性</th>
								<th scope="col">動作</th>
							</tr>
						</thead>
						<tbody>
							{responses.map((response) => {
								const key = responseKey(response);
								const acceptable = isAcceptableQuote(response.acceptability);
								const isExpanded = expanded === key;
								return (
									<React.Fragment key={key}>
										<tr
											data-shortlisted={response.shortlisted || undefined}
											data-acceptable={acceptable || undefined}
										>
											<td data-label="賣家與版本">
												<strong>{response.seller.displayName}</strong>
												<span>
													{`${shortVersionLabel(response)}｜送出於 ${taipeiOrDash(response.submittedAt)}`}
												</span>
												{response.outsideBuyerRequestedRange ? (
													<span className={styles.flag}>
														超出你的希望詢價區間
													</span>
												) : null}
											</td>
											<td data-label={t("quoteUnitPriceLabel")}>
												{texts.unitPrice(response)}
											</td>
											<td data-label="供貨量">
												{texts.offeredQuantity(response)}
											</td>
											<td data-label="總額">
												<strong>
													{formatTwdAmount(response.quote.totalAmount)}
												</strong>
												<span>
													{
														TAX_INCLUSION_BASIS_LABEL[
															response.quote.taxInclusionBasis
														]
													}
												</span>
											</td>
											<td data-label={t("quoteHandlingDays")}>
												{handlingDaysText(response.quote.handlingDays)}
											</td>
											<td data-label="有效至">
												{taipeiOrDash(response.quote.validUntil)}
											</td>
											<td data-label="可接受性">
												<span
													className={styles.acceptability}
													data-acceptable={acceptable || undefined}
												>
													{quoteAcceptabilityLabel(ut, response.acceptability)}
												</span>
											</td>
											<td data-label="動作">
												<div className={styles.rowActions}>
													<Button
														size="sm"
														variant="bordered"
														color="default"
														aria-expanded={isExpanded}
														onClick={() => setExpanded(isExpanded ? null : key)}
													>
														{isExpanded ? "收合明細" : "查看明細"}
													</Button>
													{acceptable ? (
														<Button
															size="sm"
															href={`/checkout?${new URLSearchParams({
																request_id: requestId,
																seller_response_id: response.sellerResponseId,
																version: response.sellerResponseVersion,
																...(conversationId
																	? { conversation_id: conversationId }
																	: {}),
															})}`}
														>
															{t("quoteAcceptAndCheckout")}
														</Button>
													) : null}
													<Button
														size="sm"
														variant={
															response.shortlisted ? "bordered" : "solid"
														}
														color={response.shortlisted ? "default" : "primary"}
														isLoading={pendingShortlist === key}
														loadingLabel="更新中"
														onClick={() => void toggleShortlist(response)}
													>
														{response.shortlisted
															? `將 ${response.seller.displayName} 移出比較`
															: `將 ${response.seller.displayName} 加入比較`}
													</Button>
												</div>
											</td>
										</tr>
										{isExpanded ? (
											<tr className={styles.detailRow}>
												<td colSpan={8}>
													<QuoteDetail response={response} />
												</td>
											</tr>
										) : null}
									</React.Fragment>
								);
							})}
						</tbody>
					</table>
				</div>
			)}
		</section>
	);
}

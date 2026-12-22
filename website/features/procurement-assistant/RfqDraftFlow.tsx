"use client";

import { useLocale, useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { Button } from "@/components/ui";
import type {
	DeliveryArea,
	ProcurementCandidate,
	ProcurementSlots,
} from "@/features/procurement-assistant/types";
import { formatTaipeiDateTime, formatTaipeiIsoDate } from "@/lib/date/taipei";
import { useUiText } from "@/lib/i18n/ui-text";
import {
	buyerCurrencyName,
	buyerCurrencySymbol,
	formatBuyerAmount,
} from "./buyer-currency";
import { countSelectedRecipients } from "./candidate-grouping";
import DeliveryAreaPicker from "./DeliveryAreaPicker";
import ReferenceImagesField from "./ReferenceImagesField";
import type { AttachedImage } from "./reference-images";
import {
	BUYER_NOTE_MAX_LENGTH,
	type RfqCommandFailure,
	type RfqCommandResult,
	type RfqPricePreview,
	type RfqPricePreviewCommand,
	validateBuyerDesiredRange,
} from "./rfq-price-contract";
import {
	publicationAudienceIdentityOf,
	type RfqPublicationApproval,
	type RfqPublicationExecuteCommand,
	type RfqPublicationPreviewCommand,
	type RfqPublicationResult,
} from "./rfq-publication-contract";
import { deliveryAreaText } from "./session-logic";
import { unitLabel } from "./unit-label";

interface RfqDraftFlowProps {
	requestId: string | null;
	revisionId: string | null;
	candidateSetId: string;
	slots: ProcurementSlots;
	buyerCurrencyCode: string;
	candidates: ProcurementCandidate[];
	onBackToCandidates: () => void;
	onReturnToConversation: () => void;
	onPreviewRfqPrice: (
		command: RfqPricePreviewCommand,
	) => Promise<RfqCommandResult<RfqPricePreview>>;
	onRefreshSnapshot: () => Promise<boolean>;
	onPreviewRfqPublication: (
		command: RfqPublicationPreviewCommand,
	) => Promise<RfqCommandResult<RfqPublicationApproval>>;
	onExecuteRfqPublication: (
		command: RfqPublicationExecuteCommand,
	) => Promise<RfqCommandResult<RfqPublicationResult>>;
	onInteractionLockChange?: (locked: boolean) => void;
	onPublicationExecuted?: () => void;
	approvalEnabled: boolean;
	published?: boolean;
	referenceImagesChange?: {
		value: AttachedImage[];
		unsent: boolean;
		uploading: boolean;
		sending: boolean;
		pending: boolean;
		onUploadingChange: (uploading: boolean) => void;
		onChange: (images: AttachedImage[], blocked: boolean) => void;
		onDiscard: () => void;
	};
	addressChange?: {
		returnPath: string;
		pending: boolean;
		onChange: (area: DeliveryArea, addressLabel: string) => Promise<void>;
	};
}

type RemoteState<T> =
	| { status: "idle" }
	| { status: "loading" }
	| { status: "success"; data: T }
	| { status: "error"; error: RfqCommandFailure };

interface StoredPublicationPreviewId {
	fingerprint: string;
	clientRequestId: string;
}

const STEP_LABELS = ["需求版本", "預計邀請", "價格確認", "快照確認"] as const;
const RECONFIRM_STEP = 3;

function revisionLabel(revisionId: string | null): string {
	if (!revisionId) return "尚未取得需求版本";
	return `需求版本 ${revisionId.slice(-6)}`;
}

function createClientRequestId(): string {
	return crypto.randomUUID();
}

function shortIdentity(value: string): string {
	return value.length <= 12 ? value : `${value.slice(0, 6)}…${value.slice(-6)}`;
}

function isStaleRevision(failure: RfqCommandFailure): boolean {
	return failure.code === "STALE_REVISION" || failure.code === "STALE_CONTEXT";
}

function RefreshSnapshotButton({
	loading,
	onRefresh,
}: {
	loading: boolean;
	onRefresh: () => void;
}) {
	return (
		<Button
			variant="bordered"
			isLoading={loading}
			loadingLabel="讀取中…"
			onClick={onRefresh}
		>
			讀取最新需求
		</Button>
	);
}

function QuoteTotalRange({ preview }: { preview: RfqPricePreview }) {
	const ut = useUiText();
	const total = preview.quoteTotalRange;
	if (!total) return null;
	return (
		<div className="assistant-rfq-guidance__quote-total">
			<div>
				<small>詢價總額區間</small>
				<strong>
					{`${formatBuyerAmount(total.lowerBoundAmount, preview.buyerCurrencyCode)} — ${formatBuyerAmount(total.upperBoundAmount, preview.buyerCurrencyCode)}`}
				</strong>
				<small>
					{`${total.quantity} ${unitLabel(ut, total.quantityUnit)}・依本次單價範圍計算`}
				</small>
			</div>
		</div>
	);
}

const MAX_RESPONSE_DEADLINE_DAYS = 90;

export default function RfqDraftFlow({
	requestId,
	revisionId,
	candidateSetId,
	slots,
	buyerCurrencyCode,
	candidates,
	onBackToCandidates,
	onReturnToConversation,
	onPreviewRfqPrice,
	onRefreshSnapshot,
	onPreviewRfqPublication,
	onExecuteRfqPublication,
	onInteractionLockChange,
	onPublicationExecuted,
	approvalEnabled,
	published = false,
	addressChange,
	referenceImagesChange,
}: RfqDraftFlowProps) {
	const t = useTranslations("procurementAssistant");
	const ut = useUiText();
	const locale = useLocale();
	const [step, setStep] = React.useState(0);
	const [areaPickerOpen, setAreaPickerOpen] = React.useState(false);
	const [furthestStep, setFurthestStep] = React.useState(0);
	const [desiredPriceLower, setDesiredPriceLower] = React.useState("");
	const [desiredPriceUpper, setDesiredPriceUpper] = React.useState("");
	const [previewState, setPreviewState] = React.useState<
		RemoteState<RfqPricePreview>
	>({ status: "idle" });
	const [snapshotReconfirmed, setSnapshotReconfirmed] = React.useState(false);
	const [buyerNote, setBuyerNote] = React.useState("");
	const [exactMatchRequired, setExactMatchRequired] = React.useState(false);
	const [publicationReconfirmed, setPublicationReconfirmed] =
		React.useState(false);
	const [responseDeadline, setResponseDeadline] = React.useState("");
	const hasRecipients = candidates.length > 0;
	const recipientBreakdown = React.useMemo(() => {
		const recipients = countSelectedRecipients(candidates);
		return recipients > 0 ? t("sellerCount", { count: recipients }) : "";
	}, [candidates, t]);
	const [publicationState, setPublicationState] = React.useState<
		RemoteState<RfqPublicationApproval>
	>({ status: "idle" });
	const publicationInFlightRef = React.useRef(false);
	const publicationOperationRef = React.useRef(0);

	const publicationAudienceIdentity = React.useMemo(
		() =>
			publicationAudienceIdentityOf(
				candidateSetId,
				candidates.map((candidate) => candidate.candidateId),
			),
		[candidateSetId, candidates],
	);
	const previousAudienceIdentityRef = React.useRef(publicationAudienceIdentity);
	const publicationApprovalIdentityRef = React.useRef<string | null>(null);
	const invalidatePublicationApproval = React.useCallback(() => {
		publicationOperationRef.current += 1;
		publicationApprovalIdentityRef.current = null;
		setPublicationReconfirmed(false);
		setPublicationState({ status: "idle" });
	}, []);
	const [executionState, setExecutionState] = React.useState<
		RemoteState<RfqPublicationResult>
	>({ status: "idle" });
	const executionInFlightRef = React.useRef(false);
	const executeCommandRef = React.useRef<{
		approvalFingerprint: string;
		clientRequestId: string;
	} | null>(null);
	const [refreshingSnapshot, setRefreshingSnapshot] = React.useState(false);
	const publicationPreviewIdRef =
		React.useRef<StoredPublicationPreviewId | null>(null);
	const previewOperationRef = React.useRef(0);
	const previewInFlightRef = React.useRef<number | null>(null);
	const resultHeadingRef = React.useRef<HTMLHeadingElement>(null);

	const quantity = slots.quantity ? String(slots.quantity) : "";
	const unit = unitLabel(ut, slots.unit);
	const deliveryArea = deliveryAreaText(slots.deliveryArea);
	const deliveryDate = slots.deliveryDate ?? "";
	const subject = slots.item ? `${slots.item}採購詢價` : "採購詢價";
	const itemResolution = slots.itemResolution;
	const details = [
		slots.item ?? "",
		slots.spec ? t("specSummary", { spec: slots.spec }) : "",
	]
		.filter(Boolean)
		.join("\n");
	const hasRequiredContext = Boolean(
		requestId && revisionId && quantity && unit && deliveryArea,
	);
	const currencyCode =
		(previewState.status === "success"
			? previewState.data.buyerCurrencyCode
			: "") || buyerCurrencyCode;
	const desiredRangeError = validateBuyerDesiredRange(
		desiredPriceLower,
		desiredPriceUpper,
		currencyCode,
		locale,
		t,
	);
	const todayTaipei = formatTaipeiIsoDate(Date.now());
	const latestDeadlineTaipei = formatTaipeiIsoDate(
		Date.now() + MAX_RESPONSE_DEADLINE_DAYS * 24 * 60 * 60 * 1000,
	);
	const responseDeadlineError =
		responseDeadline && todayTaipei && responseDeadline < todayTaipei
			? "回覆期限不能早於今天"
			: responseDeadline &&
					latestDeadlineTaipei &&
					responseDeadline > latestDeadlineTaipei
				? t("rfqResponseDeadlineTooLate")
				: null;
	const desiredRangeBlocking = Boolean(desiredRangeError);
	const preview = previewState.status === "success" ? previewState.data : null;
	const publicationLocked =
		executionState.status === "loading" || executionState.status === "success";
	const imagesBlocking = Boolean(
		referenceImagesChange?.uploading || referenceImagesChange?.unsent,
	);
	const imagesLocked = published || publicationLocked;
	const imagesBusy = imagesLocked || Boolean(referenceImagesChange?.pending);
	const imagesBusyRef = React.useRef(imagesBusy);
	imagesBusyRef.current = imagesBusy;
	const canProceed = Boolean(
		approvalEnabled &&
			preview &&
			snapshotReconfirmed &&
			!refreshingSnapshot &&
			!imagesBlocking,
	);

	const clearDerivedPriceState = React.useCallback(() => {
		previewOperationRef.current += 1;
		setPreviewState({ status: "idle" });
		setSnapshotReconfirmed(false);
		invalidatePublicationApproval();
	}, [invalidatePublicationApproval]);

	React.useEffect(() => {
		if (previousAudienceIdentityRef.current === publicationAudienceIdentity)
			return;
		previousAudienceIdentityRef.current = publicationAudienceIdentity;
		invalidatePublicationApproval();
	}, [invalidatePublicationApproval, publicationAudienceIdentity]);

	React.useEffect(() => {
		onInteractionLockChange?.(
			publicationState.status === "loading" ||
				executionState.status === "loading",
		);
		return () => onInteractionLockChange?.(false);
	}, [publicationState.status, executionState.status, onInteractionLockChange]);

	const runPreview = React.useCallback(async () => {
		if (
			previewInFlightRef.current === previewOperationRef.current ||
			publicationLocked ||
			imagesBlocking ||
			!requestId ||
			!revisionId
		)
			return;
		if (!deliveryArea || !quantity || !unit) {
			setPreviewState({
				status: "error",
				error: {
					code: "STALE_CONTEXT",
					detail: t("rfqMissingContext"),
					retryable: false,
				},
			});
			return;
		}
		if (desiredRangeBlocking) {
			return;
		}

		const command: RfqPricePreviewCommand = {
			expectedRevisionId: revisionId,
			buyerRequestedRange: {
				lowerBoundAmount: desiredPriceLower.trim(),
				upperBoundAmount: desiredPriceUpper.trim(),
			},
		};
		setSnapshotReconfirmed(false);
		invalidatePublicationApproval();
		const operation = previewOperationRef.current + 1;
		previewOperationRef.current = operation;
		previewInFlightRef.current = operation;
		setPreviewState({ status: "loading" });
		try {
			const result = await onPreviewRfqPrice(command);
			if (previewOperationRef.current !== operation) return;
			if (
				result.ok &&
				(result.data.buyerRequestedRange.lowerBoundAmount !==
					command.buyerRequestedRange.lowerBoundAmount ||
					result.data.buyerRequestedRange.upperBoundAmount !==
						command.buyerRequestedRange.upperBoundAmount)
			) {
				setPreviewState({
					status: "error",
					error: {
						code: "INVALID_RESPONSE",
						detail: "取得的區間與本次設定不一致，請重試。",
						retryable: true,
					},
				});
				return;
			}
			setPreviewState(
				result.ok
					? { status: "success", data: result.data }
					: { status: "error", error: result.error },
			);
		} finally {
			if (previewInFlightRef.current === operation) {
				previewInFlightRef.current = null;
			}
		}
	}, [
		deliveryArea,
		desiredPriceLower,
		desiredPriceUpper,
		desiredRangeBlocking,
		imagesBlocking,
		invalidatePublicationApproval,
		onPreviewRfqPrice,
		publicationLocked,
		quantity,
		requestId,
		revisionId,
		t,
		unit,
	]);

	React.useEffect(() => {
		if (previewState.status !== "error") return;
		resultHeadingRef.current?.focus();
	}, [previewState.status]);

	const runPublicationPreview = React.useCallback(async () => {
		if (
			publicationInFlightRef.current ||
			imagesBlocking ||
			!hasRecipients ||
			!publicationReconfirmed ||
			responseDeadlineError ||
			!preview ||
			!revisionId ||
			publicationState.status === "success"
		)
			return;
		const selectedCandidateIds = candidates.map(
			(candidate) => candidate.candidateId,
		);
		const input = {
			expectedRevisionId: revisionId,
			buyerRequestedRange: {
				lowerBoundAmount: preview.buyerRequestedRange.lowerBoundAmount,
				upperBoundAmount: preview.buyerRequestedRange.upperBoundAmount,
			},
			buyerNote: buyerNote.trim(),
			exactMatchRequired,
			candidateSetId,
			selectedCandidateIds,
			responseDeadline: responseDeadline || undefined,
		};
		const fingerprint = JSON.stringify(input);
		const stored = publicationPreviewIdRef.current;
		const clientRequestId =
			stored?.fingerprint === fingerprint
				? stored.clientRequestId
				: createClientRequestId();
		publicationPreviewIdRef.current = { fingerprint, clientRequestId };
		const operation = publicationOperationRef.current + 1;
		publicationOperationRef.current = operation;
		publicationInFlightRef.current = true;
		setPublicationState({ status: "loading" });
		try {
			const result = await onPreviewRfqPublication({
				clientRequestId,
				...input,
			});
			if (publicationOperationRef.current !== operation) return;
			publicationApprovalIdentityRef.current = result.ok
				? publicationAudienceIdentityOf(candidateSetId, selectedCandidateIds)
				: null;
			setPublicationState(
				result.ok
					? { status: "success", data: result.data }
					: { status: "error", error: result.error },
			);
		} finally {
			publicationInFlightRef.current = false;
		}
	}, [
		buyerNote,
		candidateSetId,
		candidates,
		exactMatchRequired,
		hasRecipients,
		imagesBlocking,
		onPreviewRfqPublication,
		preview,
		publicationReconfirmed,
		publicationState.status,
		responseDeadline,
		responseDeadlineError,
		revisionId,
	]);

	const runPublicationExecute = React.useCallback(async () => {
		const current =
			publicationState.status === "success" ? publicationState.data : null;
		if (
			executionInFlightRef.current ||
			imagesBlocking ||
			!current ||
			!revisionId ||
			executionState.status === "success"
		)
			return;
		if (
			publicationApprovalIdentityRef.current !== publicationAudienceIdentity
		) {
			invalidatePublicationApproval();
			return;
		}
		const approvalFingerprint = `${current.approvalId}:${current.approvalVersion}:${current.sellerFacingPayloadHash}`;
		const stored = executeCommandRef.current;
		const clientRequestId =
			stored?.approvalFingerprint === approvalFingerprint
				? stored.clientRequestId
				: createClientRequestId();
		executeCommandRef.current = { approvalFingerprint, clientRequestId };
		executionInFlightRef.current = true;
		setExecutionState({ status: "loading" });
		try {
			const outcome = await onExecuteRfqPublication({
				clientRequestId,
				expectedRevisionId: revisionId,
				approval: current,
			});
			setExecutionState(
				outcome.ok
					? { status: "success", data: outcome.data }
					: { status: "error", error: outcome.error },
			);
			if (outcome.ok) onPublicationExecuted?.();
			else if (outcome.error.code === "STALE_APPROVAL") {
				invalidatePublicationApproval();
			}
		} finally {
			executionInFlightRef.current = false;
		}
	}, [
		executionState.status,
		imagesBlocking,
		invalidatePublicationApproval,
		onExecuteRfqPublication,
		onPublicationExecuted,
		publicationAudienceIdentity,
		publicationState,
		revisionId,
	]);

	const handleResponseDeadlineChange = (value: string) => {
		setResponseDeadline(value);
		setPublicationState({ status: "idle" });
	};

	const handleRefreshSnapshot = async () => {
		if (refreshingSnapshot) return;
		setRefreshingSnapshot(true);
		try {
			if (await onRefreshSnapshot()) clearDerivedPriceState();
		} finally {
			setRefreshingSnapshot(false);
		}
	};

	const goToStep = (nextStep: number) => {
		if (imagesBlocking) return;
		if (publicationLocked && nextStep !== 2 && nextStep !== RECONFIRM_STEP)
			return;
		if (nextStep === RECONFIRM_STEP && !(preview && snapshotReconfirmed))
			return;
		setStep(nextStep);
		setFurthestStep((current) => Math.max(current, nextStep));
	};

	const activeError =
		previewState.status === "error" ? previewState.error : null;
	const basisSuffix = unit ? `／${unit}` : "";

	return (
		<section
			className="assistant-rfq-draft"
			aria-labelledby="assistant-rfq-draft-title"
			data-request-id={requestId ?? undefined}
			data-candidate-set-id={candidateSetId}
		>
			<header className="assistant-rfq-draft__intro">
				<h2 id="assistant-rfq-draft-title">核對需求與價格</h2>
				<p>設定希望詢價區間；確認後仍需另外發布詢價。</p>
				<small>{revisionLabel(revisionId)}</small>
			</header>

			<nav className="assistant-rfq-draft__steps" aria-label="價格確認步驟">
				{STEP_LABELS.map((label, index) => (
					<button
						key={label}
						type="button"
						disabled={
							imagesBlocking ||
							index > furthestStep ||
							(publicationLocked && index !== 2 && index !== RECONFIRM_STEP)
						}
						aria-current={step === index ? "step" : undefined}
						data-complete={index < step || undefined}
						onClick={() => goToStep(index)}
					>
						<span>{index + 1}</span>
						<strong>{label}</strong>
					</button>
				))}
			</nav>

			<div className="assistant-rfq-draft__content">
				{step === 0 ? (
					<section className="assistant-rfq-draft__section">
						<header>
							<span className="assistant-rfq-draft__section-icon">
								<AppIcon name="document" size={19} aria-hidden="true" />
							</span>
							<div>
								<h3>目前需求版本</h3>
							</div>
						</header>
						<div className="assistant-rfq-draft__fields">
							<label>
								<span>詢價主旨</span>
								<input value={subject} readOnly />
							</label>
							<label>
								<span>需求內容</span>
								<textarea value={details} readOnly rows={3} />
							</label>
							{referenceImagesChange || slots.referenceImages ? (
								<ReferenceImagesField
									value={
										referenceImagesChange?.value ?? slots.referenceImages ?? []
									}
									onChange={(images) =>
										referenceImagesChange?.onChange(
											images,
											imagesBusyRef.current,
										)
									}
									onUploadingChange={referenceImagesChange?.onUploadingChange}
									disabled={
										!referenceImagesChange ||
										referenceImagesChange.uploading ||
										imagesBusy
									}
								/>
							) : null}
							{referenceImagesChange?.unsent &&
							!referenceImagesChange.sending ? (
								<div role="status">
									<p>
										{imagesLocked
											? t("referenceImagesUnsentPublished")
											: t("referenceImagesUnsent")}
									</p>
									{imagesLocked ? null : (
										<Button
											variant="bordered"
											color="default"
											size="sm"
											disabled={imagesBusy}
											onClick={() =>
												referenceImagesChange.onChange(
													referenceImagesChange.value,
													imagesBusyRef.current,
												)
											}
										>
											{t("referenceImagesResend")}
										</Button>
									)}
									<Button
										variant="light"
										color="default"
										size="sm"
										onClick={referenceImagesChange.onDiscard}
									>
										{t("referenceImagesDiscard")}
									</Button>
								</div>
							) : null}
							<div className="assistant-rfq-draft__field-row">
								<label>
									<span>需求數量</span>
									<input value={quantity} readOnly />
								</label>
								<label>
									<span>單位</span>
									<input value={unit} readOnly />
								</label>
							</div>
							<div className="assistant-rfq-draft__field-row">
								<div>
									<label>
										<span>{t("deliveryAreaLabel")}</span>
										<input value={deliveryArea} readOnly />
									</label>
									{addressChange ? (
										<button
											type="button"
											className="assistant-rfq-draft__field-action"
											disabled={
												published || publicationLocked || addressChange.pending
											}
											onClick={() => setAreaPickerOpen((open) => !open)}
										>
											{t("changeDeliveryArea")}
										</button>
									) : null}
								</div>
								<label>
									<span>交貨日期</span>
									<input value={deliveryDate} readOnly />
								</label>
							</div>
							{itemResolution ? (
								<label>
									<span>品項分類（你已確認）</span>
									<input value={itemResolution.displayValue} readOnly />
								</label>
							) : null}
							<p className="assistant-rfq-draft__readonly-help">
								{t("rfqReadonlyHelp")}
							</p>
							{addressChange && areaPickerOpen ? (
								<DeliveryAreaPicker
									pending={
										published || publicationLocked || addressChange.pending
									}
									returnPath={addressChange.returnPath}
									onPick={(area, addressLabel) => {
										setAreaPickerOpen(false);
										void addressChange.onChange(area, addressLabel);
									}}
								/>
							) : null}
						</div>
					</section>
				) : null}

				{step === 1 ? (
					<div className="assistant-rfq-draft__recipient-view">
						<section className="assistant-rfq-draft__section">
							<header>
								<span className="assistant-rfq-draft__section-icon">
									<AppIcon name="people" size={19} aria-hidden="true" />
								</span>
								<div>
									<h3>預計邀請 {candidates.length} 筆候選</h3>
								</div>
								<button type="button" onClick={onBackToCandidates}>
									調整名單
								</button>
							</header>
							<div className="assistant-rfq-draft__recipients">
								{candidates.map((candidate) => (
									<article key={candidate.candidateId}>
										<span className="assistant-rfq-draft__recipient-mark">
											<AppIcon name="bag" size={19} aria-hidden="true" />
										</span>
										<div>
											<strong>{candidate.displayName}</strong>
										</div>
									</article>
								))}
							</div>
						</section>
						<div className="assistant-rfq-draft__notice" data-tone="info">
							<AppIcon name="info" size={18} aria-hidden="true" />
							<div>
								<strong>這份名單尚未固定</strong>
								<p>{t("recipientsNotFixed")}</p>
							</div>
						</div>
					</div>
				) : null}

				{step === 2 ? (
					<div className="assistant-rfq-draft__review">
						<section className="assistant-rfq-draft__requirement-summary">
							<dl>
								<div>
									<dt>品項</dt>
									<dd>{slots.item ?? "—"}</dd>
								</div>
								<div>
									<dt>數量</dt>
									<dd>{[quantity, unit].filter(Boolean).join(" ") || "—"}</dd>
								</div>
								<div>
									<dt>{t("deliveryAreaLabel")}</dt>
									<dd>{deliveryArea || "—"}</dd>
								</div>
							</dl>
							<p>供應商回價時提供實際品相與驗收條件。</p>
						</section>

						<div className="assistant-rfq-draft__notice" data-tone="info">
							<AppIcon name="shield" size={19} aria-hidden="true" />
							<div>
								<strong>這一步只確認需求與價格範圍</strong>
								<p>不會建立邀請、不會通知供應商，也不代表成交價格。</p>
							</div>
						</div>

						<section
							className="assistant-rfq-guidance"
							aria-labelledby="assistant-rfq-guidance-title"
						>
							<header className="assistant-rfq-guidance__head">
								<span className="assistant-rfq-draft__section-icon">
									<AppIcon name="chart" size={19} aria-hidden="true" />
								</span>
								<div>
									<h3 id="assistant-rfq-guidance-title">希望詢價區間</h3>
									<p>
										請先取得價格試算，再核對本次希望詢價區間；尚未送出的輸入不會納入確認。
									</p>
								</div>
								<span
									className="assistant-rfq-guidance__state"
									data-mode={previewState.status}
								>
									{previewState.status === "loading"
										? "查詢中"
										: preview
											? "已取得"
											: "待查詢"}
								</span>
							</header>

							{previewState.status === "loading" ? (
								<div
									className="assistant-rfq-guidance__loading"
									role="status"
									aria-live="polite"
								>
									正在建立無參考價試算…
								</div>
							) : null}

							{activeError ? (
								<div className="assistant-rfq-guidance__error" role="alert">
									<h3 ref={resultHeadingRef} tabIndex={-1}>
										目前無法完成價格確認
									</h3>
									<p>{activeError.detail}</p>
									<div>
										{isStaleRevision(activeError) ? (
											<RefreshSnapshotButton
												loading={refreshingSnapshot}
												onRefresh={() => void handleRefreshSnapshot()}
											/>
										) : null}
										{activeError.retryable ? (
											<Button
												variant="bordered"
												onClick={() => void runPreview()}
											>
												以原操作重試
											</Button>
										) : null}
										{activeError.code === "INVALID_ARGUMENT" ||
										activeError.code === "REQUIREMENT_NOT_READY" ||
										activeError.code === "CONVERSATION_GONE" ? (
											<Button
												variant="bordered"
												onClick={onReturnToConversation}
											>
												回到對話修改需求
											</Button>
										) : null}
									</div>
								</div>
							) : null}

							{preview ? (
								<div className="assistant-rfq-guidance__price">
									<div className="assistant-rfq-guidance__price-copy">
										<p>
											價格成分為商品本身，不含運費；真正價格由供應商回價、買家接受後形成。
										</p>
									</div>
								</div>
							) : null}

							{previewState.status !== "success" ? (
								<div className="assistant-rfq-guidance__desired">
									<div>
										<small>
											{t("rangeUnit", {
												currency: buyerCurrencyName(currencyCode, locale),
											})}
										</small>
										<strong>自行設定希望詢價區間</strong>
										<p>取得完整的計價單位與數量後才可確認。</p>
									</div>
									<div className="assistant-rfq-guidance__desired-fields">
										<label>
											<span>希望下限</span>
											<span className="assistant-rfq-guidance__money-input">
												<span aria-hidden="true">
													{buyerCurrencySymbol(currencyCode)}
												</span>
												<input
													value={desiredPriceLower}
													onChange={(event) => {
														setDesiredPriceLower(event.currentTarget.value);
														clearDerivedPriceState();
													}}
													disabled={publicationLocked}
													inputMode="numeric"
													pattern="[1-9][0-9]*"
													aria-describedby="assistant-rfq-desired-range-error"
													aria-invalid={
														desiredRangeBlocking ? "true" : undefined
													}
												/>
											</span>
										</label>
										<label>
											<span>希望上限</span>
											<span className="assistant-rfq-guidance__money-input">
												<span aria-hidden="true">
													{buyerCurrencySymbol(currencyCode)}
												</span>
												<input
													value={desiredPriceUpper}
													onChange={(event) => {
														setDesiredPriceUpper(event.currentTarget.value);
														clearDerivedPriceState();
													}}
													disabled={publicationLocked}
													inputMode="numeric"
													pattern="[1-9][0-9]*"
													aria-describedby="assistant-rfq-desired-range-error"
													aria-invalid={
														desiredRangeBlocking ? "true" : undefined
													}
												/>
											</span>
										</label>
										<Button
											disabled={publicationLocked || desiredRangeBlocking}
											onClick={() => void runPreview()}
										>
											取得無參考價試算
										</Button>
									</div>
									<p
										id="assistant-rfq-desired-range-error"
										className="assistant-rfq-guidance__range-help"
										data-error={
											desiredRangeBlocking ? desiredRangeError : undefined
										}
										aria-live="polite"
									>
										{desiredRangeBlocking ? desiredRangeError : null}
									</p>
								</div>
							) : null}

							{preview ? (
								<>
									{preview.buyerRequestedRange ? (
										<div className="assistant-rfq-guidance__server-range">
											<div>
												<small>你設定的希望詢價區間</small>
												<strong>
													{formatBuyerAmount(
														preview.buyerRequestedRange.lowerBoundAmount,
														currencyCode,
													)}{" "}
													—{" "}
													{formatBuyerAmount(
														preview.buyerRequestedRange.upperBoundAmount,
														currencyCode,
													)}
												</strong>
											</div>
											<div>
												<small>價格基準</small>
												<strong>
													{unit ? t("priceBasisPerUnit", { unit }) : "尚未取得"}
												</strong>
											</div>
											<Button
												variant="bordered"
												disabled={publicationLocked}
												onClick={() => void runPreview()}
											>
												重新產生價格試算
											</Button>
										</div>
									) : null}
									<QuoteTotalRange preview={preview} />
								</>
							) : null}
						</section>

						<section
							className="assistant-rfq-snapshot"
							aria-labelledby="assistant-rfq-snapshot-title"
						>
							<header>
								<span className="assistant-rfq-draft__section-icon">
									<AppIcon name="lock" size={19} aria-hidden="true" />
								</span>
								<div>
									<h3 id="assistant-rfq-snapshot-title">確認本次需求與價格</h3>
									<p>{t("snapshotApprovalHint")}</p>
								</div>
								<span className="assistant-rfq-snapshot__state">
									{snapshotReconfirmed
										? "已確認"
										: preview
											? "可確認"
											: "等待價格"}
								</span>
							</header>
							<div className="assistant-rfq-snapshot__facts">
								<div>
									<small>需求版本</small>
									<strong>{revisionLabel(revisionId)}</strong>
								</div>
								<div>
									<small>邀請名單</small>
									<strong>尚待正式發布固定</strong>
								</div>
							</div>
							<div className="assistant-rfq-snapshot__note">
								<label htmlFor="assistant-rfq-buyer-note">
									<strong>給供應商的補充說明</strong>
									<small>
										選填。這段字會原文轉給供應商，最多 {BUYER_NOTE_MAX_LENGTH}{" "}
										字。
									</small>
								</label>
								<textarea
									id="assistant-rfq-buyer-note"
									rows={3}
									maxLength={BUYER_NOTE_MAX_LENGTH}
									value={buyerNote}
									disabled={!preview || !approvalEnabled || publicationLocked}
									placeholder={t("buyerNotePlaceholder")}
									onChange={(event) => {
										setBuyerNote(event.currentTarget.value);
										invalidatePublicationApproval();
									}}
								/>
								<p
									className="assistant-rfq-snapshot__note-count"
									aria-live="polite"
								>
									{buyerNote.length} / {BUYER_NOTE_MAX_LENGTH}
								</p>
							</div>
							<label className="assistant-rfq-snapshot__confirmation">
								<input
									type="checkbox"
									checked={exactMatchRequired}
									disabled={!preview || !approvalEnabled || publicationLocked}
									onChange={(event) => {
										setExactMatchRequired(event.currentTarget.checked);
										invalidatePublicationApproval();
									}}
								/>
								<span>
									<strong>{t("exactMatchRequiredLabel")}</strong>
								</span>
							</label>
							<label className="assistant-rfq-snapshot__confirmation">
								<input
									type="checkbox"
									checked={snapshotReconfirmed}
									disabled={!preview || !approvalEnabled || publicationLocked}
									onChange={(event) =>
										setSnapshotReconfirmed(event.currentTarget.checked)
									}
								/>
								<span>
									<strong>我已核對這份需求版本與價格範圍</strong>
									<small>
										{!approvalEnabled
											? "此環境尚未啟用價格確認。"
											: "這次確認不包含候選名單、截止時間與通知設定。"}
									</small>
								</span>
							</label>
						</section>
					</div>
				) : null}

				{step === RECONFIRM_STEP && preview ? (
					<div className="assistant-rfq-reconfirm">
						<header className="assistant-rfq-reconfirm__intro">
							<h3
								id="assistant-rfq-reconfirm-title"
								ref={resultHeadingRef}
								tabIndex={-1}
							>
								重新確認 RFQ 快照
							</h3>
							<span className="assistant-rfq-reconfirm__state">待買家確認</span>
						</header>

						<div className="assistant-rfq-reconfirm__grid">
							<section
								className="assistant-rfq-reconfirm__block"
								aria-labelledby="assistant-rfq-reconfirm-requirement"
							>
								<h4 id="assistant-rfq-reconfirm-requirement">1. 需求條件</h4>
								<dl>
									<div>
										<dt>品項</dt>
										<dd>{slots.item ?? "—"}</dd>
									</div>
									<div>
										<dt>數量</dt>
										<dd>{[quantity, unit].filter(Boolean).join(" ") || "—"}</dd>
									</div>
									<div>
										<dt>配送</dt>
										<dd>{deliveryArea || "—"}</dd>
									</div>
									{slots.deliveryDate ? (
										<div>
											<dt>希望到貨</dt>
											<dd>{slots.deliveryDate}</dd>
										</div>
									) : null}
								</dl>
								<p>供應商回價時提供實際品相與驗收條件。</p>
							</section>

							<section
								className="assistant-rfq-reconfirm__block"
								aria-labelledby="assistant-rfq-reconfirm-basis"
							>
								<h4 id="assistant-rfq-reconfirm-basis">2. 價格基準</h4>
								<dl>
									<div>
										<dt>買家希望詢價</dt>
										<dd>
											{`${formatBuyerAmount(preview.buyerRequestedRange.lowerBoundAmount, currencyCode)}–${formatBuyerAmount(
												preview.buyerRequestedRange.upperBoundAmount,
												currencyCode,
											)}`}
											<small>{basisSuffix}</small>
										</dd>
									</div>
								</dl>
								<div
									className="assistant-rfq-draft__notice"
									data-tone="warning"
								>
									<AppIcon name="warning" size={18} aria-hidden="true" />
									<p>詢價基準，不是成交價格</p>
								</div>
							</section>

							<section
								className="assistant-rfq-reconfirm__block"
								aria-labelledby="assistant-rfq-reconfirm-audience"
							>
								<h4 id="assistant-rfq-reconfirm-audience">3. 發布受眾</h4>
								<dl>
									<div>
										<dt>發布對象</dt>
										<dd>{recipientBreakdown}</dd>
									</div>
								</dl>
								<p>
									{hasRecipients
										? "只有這份名單上的候選會收到這筆詢價"
										: "這筆詢價沒有可指定的對象，無法發布。"}
								</p>
							</section>

							{publicationState.status === "success" ? (
								<section
									className="assistant-rfq-reconfirm__block assistant-rfq-reconfirm__block--trace"
									aria-labelledby="assistant-rfq-reconfirm-trace"
								>
									<h4 id="assistant-rfq-reconfirm-trace">4. 快照追蹤</h4>
									<dl>
										<div>
											<dt>snapshotHash</dt>
											<dd title={publicationState.data.sellerFacingPayloadHash}>
												{shortIdentity(
													publicationState.data.sellerFacingPayloadHash,
												)}
											</dd>
										</div>
										<div>
											<dt>有效至</dt>
											<dd>
												{`${formatTaipeiDateTime(publicationState.data.expiresAt)}（Asia/Taipei）`}
											</dd>
										</div>
									</dl>
								</section>
							) : null}
						</div>

						<div className="assistant-rfq-reconfirm__deadline">
							<label htmlFor="assistant-rfq-response-deadline">
								<strong>回覆期限</strong>
								<small>{t("rfqResponseDeadlineHelp")}</small>
							</label>
							<input
								id="assistant-rfq-response-deadline"
								type="date"
								value={responseDeadline}
								min={todayTaipei || undefined}
								max={latestDeadlineTaipei || undefined}
								disabled={
									publicationState.status === "loading" ||
									executionState.status === "loading" ||
									executionState.status === "success"
								}
								onChange={(event) =>
									handleResponseDeadlineChange(event.currentTarget.value)
								}
								aria-describedby="assistant-rfq-response-deadline-error"
								aria-invalid={responseDeadlineError ? "true" : undefined}
							/>
							<p
								id="assistant-rfq-response-deadline-error"
								data-error={responseDeadlineError ?? undefined}
								aria-live="polite"
							>
								{responseDeadlineError}
							</p>
						</div>

						<label className="assistant-rfq-reconfirm__confirmation">
							<input
								type="checkbox"
								checked={publicationReconfirmed}
								onChange={(event) =>
									setPublicationReconfirmed(event.currentTarget.checked)
								}
							/>
							<span>
								我已重新檢查需求、希望價格與發布受眾；確認後此快照不可變
							</span>
						</label>

						<div className="assistant-rfq-draft__notice" data-tone="warning">
							<AppIcon name="warning" size={18} aria-hidden="true" />
							<p>
								任一需求、價格、候選或受眾變更，都會使此確認失效並要求重新試算
							</p>
						</div>

						{publicationState.status === "success" ? (
							<div className="assistant-rfq-reconfirm__approval" role="status">
								<strong>
									{executionState.status === "success"
										? "發布核准已建立。"
										: "發布核准已建立，尚未送出邀請。"}
								</strong>
								<dl>
									<div>
										<dt>受眾範圍</dt>
										<dd>{`${publicationState.data.recipientCount} 位候選`}</dd>
									</div>
									<div>
										<dt>核准有效至</dt>
										<dd>
											{`${formatTaipeiDateTime(publicationState.data.expiresAt)}（Asia/Taipei）`}
										</dd>
									</div>
								</dl>
							</div>
						) : null}

						{publicationState.status === "error" ? (
							<div
								className="assistant-rfq-draft__notice"
								data-tone="warning"
								role="alert"
							>
								<AppIcon name="warning" size={18} aria-hidden="true" />
								<div>
									<strong>無法取得發布核准</strong>
									<p>{publicationState.error.detail}</p>
									{isStaleRevision(publicationState.error) ? (
										<RefreshSnapshotButton
											loading={refreshingSnapshot}
											onRefresh={() => void handleRefreshSnapshot()}
										/>
									) : null}
								</div>
							</div>
						) : null}

						{executionState.status === "success" ? (
							<div className="assistant-rfq-reconfirm__published" role="status">
								<strong>已建立發布，邀請已排入處理</strong>
								<p>
									已建立發布，正在處理。這不代表賣家已看到、已報價或已成交。
								</p>
								<dl>
									<div>
										<dt>發布編號</dt>
										<dd>{shortIdentity(executionState.data.publicationId)}</dd>
									</div>
									<div>
										<dt>發布時間</dt>
										<dd>
											{`${formatTaipeiDateTime(executionState.data.publishedAt)}（Asia/Taipei）`}
										</dd>
									</div>
								</dl>
								{executionState.data.replayed ? (
									<p>這次是同一筆發布的重試結果，沒有建立第二筆。</p>
								) : null}
							</div>
						) : null}

						{executionState.status === "error" ? (
							<div
								className="assistant-rfq-draft__notice"
								data-tone="warning"
								role="alert"
							>
								<AppIcon name="warning" size={18} aria-hidden="true" />
								<div>
									<strong>無法送出邀請</strong>
									<p>{executionState.error.detail}</p>
									{isStaleRevision(executionState.error) ? (
										<RefreshSnapshotButton
											loading={refreshingSnapshot}
											onRefresh={() => void handleRefreshSnapshot()}
										/>
									) : null}
								</div>
							</div>
						) : null}
					</div>
				) : null}
			</div>

			<footer className="assistant-rfq-draft__footer">
				<div>
					<strong>
						{step === 0
							? "先核對目前的需求"
							: step === 1
								? "名單只供正式發布時使用"
								: step === RECONFIRM_STEP
									? "這一步只取得發布核准，還不會送出"
									: canProceed
										? t("priceConfirmedNext")
										: "先取得並確認價格試算"}
					</strong>
					<small>重新整理後目前無法還原價格確認，需要重新核對。</small>
				</div>
				<div className="assistant-rfq-draft__footer-actions">
					{step === 0 ? (
						<>
							<Button
								variant="bordered"
								color="default"
								onClick={onReturnToConversation}
							>
								回到對話修改
							</Button>
							<Button
								disabled={!hasRequiredContext || imagesBlocking}
								onClick={() => goToStep(1)}
								endContent={
									<AppIcon name="arrow-right" size={17} aria-hidden="true" />
								}
							>
								查看預計名單
							</Button>
						</>
					) : null}
					{step === 1 ? (
						<>
							<Button
								variant="bordered"
								color="default"
								onClick={() => goToStep(0)}
							>
								上一步
							</Button>
							<Button
								disabled={candidates.length === 0}
								onClick={() => goToStep(2)}
								endContent={
									<AppIcon name="preview" size={17} aria-hidden="true" />
								}
							>
								取得價格範圍
							</Button>
						</>
					) : null}
					{step === 2 ? (
						<>
							<Button
								variant="bordered"
								color="default"
								disabled={publicationLocked}
								onClick={() => goToStep(1)}
							>
								上一步
							</Button>
							<Button
								disabled={!canProceed}
								onClick={() => goToStep(RECONFIRM_STEP)}
								endContent={
									<AppIcon name="lock" size={17} aria-hidden="true" />
								}
							>
								檢視不可變 RFQ 快照
							</Button>
						</>
					) : null}
					{step === RECONFIRM_STEP ? (
						<>
							<Button
								variant="bordered"
								color="default"
								onClick={() => goToStep(2)}
							>
								返回調整
							</Button>
							<Button
								variant={
									publicationState.status === "success" ? "bordered" : "solid"
								}
								color={
									publicationState.status === "success" ? "default" : "primary"
								}
								disabled={
									!hasRecipients ||
									!publicationReconfirmed ||
									Boolean(responseDeadlineError) ||
									publicationState.status === "success" ||
									imagesBlocking
								}
								isLoading={publicationState.status === "loading"}
								loadingLabel="取得核准中…"
								onClick={() => void runPublicationPreview()}
								aria-describedby={
									publicationState.status === "success"
										? undefined
										: "assistant-rfq-publication-meaning"
								}
								endContent={
									<AppIcon name="lock" size={17} aria-hidden="true" />
								}
							>
								確認並準備發布
							</Button>
							{publicationState.status === "success" ? (
								<Button
									disabled={
										executionState.status === "success" || imagesBlocking
									}
									isLoading={executionState.status === "loading"}
									loadingLabel="發布中…"
									onClick={() => void runPublicationExecute()}
									aria-describedby="assistant-rfq-publication-meaning"
									endContent={
										<AppIcon name="send" size={17} aria-hidden="true" />
									}
								>
									確認並送出邀請
								</Button>
							) : null}
						</>
					) : null}
				</div>
				{step === RECONFIRM_STEP ? (
					<p
						id="assistant-rfq-publication-meaning"
						className="assistant-rfq-draft__footer-meaning"
					>
						這會發布一筆詢價需求，不代表供應商已報價、供貨或成交。
					</p>
				) : null}
			</footer>
		</section>
	);
}

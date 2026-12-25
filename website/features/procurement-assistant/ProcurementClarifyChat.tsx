"use client";

import { procurementRejectionReason } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";
import Avatar from "@/components/shared/Avatar";
import Button from "@/components/ui/Button";
import SendButton from "@/features/messages/components/SendButton";
import { useAuth } from "@/lib/auth/context";
import { useComposerScroll } from "@/lib/hooks/useComposerScroll";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import ClarifyQuestionCard from "./ClarifyQuestionCard";
import HawkrAgentTypingRow from "./HawkrAgentTypingRow";
import { legacyReplyToBlocks, narrativeIcon } from "./narrative";
import { runCancelCopy } from "./runtime-snapshot-contract";
import { slotLabel } from "./session-logic";
import { groupLabel, shouldStartGroup } from "./transcript-groups";
import type {
	ClarifyQuestion,
	DeliveryArea,
	ProcurementChatTurn,
} from "./types";
import type { RunCancelState } from "./useProcurementSession";
import type { ReferenceImageDraft } from "./useReferenceImageDraft";

const MAX_MESSAGE_LENGTH = 2000;

const PENDING_PLACEHOLDER = "執行中，暫時無法輸入訊息...";

const RECORDED_FIELD_ICON: Readonly<Record<string, AppIconName>> = {
	item: "goods",
	quantity: "cubes",
	unit: "reorder",
	spec: "box",
	budgetPerUnit: "wallet",
	budget_per_unit: "wallet",
	deliveryArea: "location",
	delivery_address: "location",
	deliveryDate: "calendar",
	delivery_date: "calendar",
	itemResolution: "category",
	item_resolution: "category",
};

function recordedFieldIcon(key: string): AppIconName {
	return RECORDED_FIELD_ICON[key] ?? "paper";
}

function TextWithLineBreaks({ text }: { text: string }) {
	const children: React.ReactNode[] = [];
	let cursor = 0;
	for (const match of text.matchAll(/\r?\n/g)) {
		const breakAt = match.index;
		children.push(text.slice(cursor, breakAt));
		children.push(<br key={`line-break:${breakAt}`} />);
		cursor = breakAt + match[0].length;
	}
	children.push(text.slice(cursor));
	return <>{children}</>;
}

interface ProcurementClarifyChatProps {
	turns: ProcurementChatTurn[];
	restoredSummary: string | null;
	pending: boolean;

	processing?: React.ReactNode;

	justCompletedTurnId?: string | null;

	latestActivityLabel?: string;

	question?: ClarifyQuestion | null;
	onPickOption?: (option: {
		slotKey: string;
		optionId: string;
		optionLabel: string;
	}) => void;

	onSkipOption?: (payload: { slotKey: string; skip: true }) => void;

	referenceImages?: ReferenceImageDraft;

	onSubmitFreeText?: (payload: { slotKey: string; freeText: string }) => void;

	onPickArea?: (payload: {
		slotKey: string;
		deliveryArea: DeliveryArea;
		addressLabel: string;
	}) => void;
	addressReturnPath: string;
	onPickUnit?: (payload: {
		slotKey: string;
		unitOptionId: string;
		unitLabel: string;
		freeText?: string;
	}) => void;

	onSubmitItemOther?: (payload: {
		slotKey: string;
		description: string;
	}) => void;
}

export default function ProcurementClarifyChat({
	turns,
	restoredSummary,
	pending,
	processing,
	justCompletedTurnId = null,
	latestActivityLabel,
	question = null,
	onPickOption,
	onSkipOption,
	referenceImages,
	onSubmitFreeText,
	onPickUnit,
	onPickArea,
	addressReturnPath,
	onSubmitItemOther,
}: ProcurementClarifyChatProps) {
	const answeredViaChipRef = React.useRef(false);
	const { identity } = useAuth();
	const t = useTranslations("procurementAssistant");
	const ut = useUiText();
	const buyerName = identity?.nickname?.trim() || undefined;
	const buyerAvatarLabel = buyerName ? `${buyerName} 的大頭貼` : "你的大頭貼";
	const [groupNow, setGroupNow] = React.useState<number | null>(null);
	React.useEffect(() => {
		setGroupNow(Date.now());
	}, []);

	return (
		<>
			{restoredSummary ? (
				<li className="hawkr-agent-phase1__system-note" role="status">
					{restoredSummary}
				</li>
			) : null}

			{turns.length === 0 && !restoredSummary ? (
				<li className="hawkr-agent-narrative">
					<p>{t("clarifyOpening")}</p>
				</li>
			) : null}

			{turns.map((turn, index) => {
				const startsGroup = shouldStartGroup(turn, turns[index - 1]);
				return (
					<React.Fragment key={turn.id}>
						{startsGroup ? (
							<li className="thread-page__separator" role="presentation">
								<span>
									{groupLabel(turn.createdAt, groupNow ?? turn.createdAt)}
								</span>
							</li>
						) : null}
						<li
							className={
								turn.role === "buyer"
									? "hawkr-agent-message-row is-mine"
									: "hawkr-agent-narrative"
							}
						>
							<div
								className={
									turn.role === "buyer" ? "thread-page__bubble is-mine" : ""
								}
							>
								{turn.role === "assistant" ? (
									(turn.blocks ?? legacyReplyToBlocks(turn.text)).map(
										(block, index) => {
											const icon = narrativeIcon(block.kind);
											const isJustCompleted = turn.id === justCompletedTurnId;
											return (
												<div
													// biome-ignore lint/suspicious/noArrayIndexKey: blocks 無唯一 ID，順序穩定
													key={index}
													className={
														isJustCompleted
															? "hawkr-agent-narrative__block hawkr-agent-narrative__block--stagger-in"
															: "hawkr-agent-narrative__block"
													}
													style={
														isJustCompleted
															? { animationDelay: `${index * 120}ms` }
															: undefined
													}
												>
													{icon ? (
														<AppIcon name={icon} size={18} aria-hidden="true" />
													) : (
														<span aria-hidden="true" />
													)}
													<p>
														<TextWithLineBreaks text={block.text} />
													</p>
												</div>
											);
										},
									)
								) : (
									<p>
										<TextWithLineBreaks text={turn.text} />
									</p>
								)}
								{turn.role === "assistant" && turn.recordedThisTurn?.length ? (
									<ul
										className="hawkr-agent-message__facts"
										aria-label="已記下的條件"
									>
										{turn.recordedThisTurn.map((field) => (
											<li key={field.key} data-slot-key={field.key}>
												<span
													className="hawkr-agent-message__fact-icon"
													aria-hidden="true"
												>
													<AppIcon
														name={recordedFieldIcon(field.key)}
														size={18}
													/>
												</span>
												<span className="hawkr-agent-message__fact-copy">
													<span className="hawkr-agent-message__fact-label">
														{field.label}：
													</span>
													<strong className="hawkr-agent-message__fact-value">
														{field.value}
													</strong>
												</span>
											</li>
										))}
									</ul>
								) : null}
								{turn.role === "assistant" && turn.rejectedThisTurn ? (
									<aside
										className="hawkr-agent-message__rejected"
										aria-label="這輪未採用的條件"
									>
										<AppIcon name="info" size={18} aria-hidden="true" />
										<div>
											<strong>有些條件需要重新確認</strong>
											<ul>
												{turn.rejectedThisTurn.map((field) => (
													<li key={`${field.key}-${field.reason}`}>
														<span>
															{field.key === "spec"
																? t("specLabel")
																: slotLabel(field.key)}
														</span>
														<span>
															{optionalText(
																ut,
																procurementRejectionReason(field.reason),
															)}
														</span>
													</li>
												))}
											</ul>
										</div>
									</aside>
								) : null}
							</div>
							{turn.role === "buyer" ? (
								<Avatar
									src={identity?.avatarKey}
									name={buyerName}
									alt={buyerAvatarLabel}
									entity="buyer"
									fallback={buyerName ? "initial" : "placeholder"}
									className="hawkr-agent-message-avatar hawkr-agent-message-avatar--buyer"
									loading="eager"
								/>
							) : null}
						</li>
					</React.Fragment>
				);
			})}

			{pending && processing ? (
				<li className="hawkr-agent-processing-row">{processing}</li>
			) : pending ? (
				<HawkrAgentTypingRow
					label={latestActivityLabel}
					motion="SUBMITTING"
					ariaLabel="Hawkr Agent 正在整理"
				/>
			) : null}

			{!pending && question && onPickOption ? (
				<ClarifyQuestionCard
					key={question.slotKey}
					question={question}
					pending={pending}
					onPick={(option) => {
						answeredViaChipRef.current = true;
						onPickOption(option);
					}}
					onSubmitFreeText={
						onSubmitFreeText
							? (freeText) =>
									onSubmitFreeText({ slotKey: question.slotKey, freeText })
							: undefined
					}
					onSubmitItemOther={
						onSubmitItemOther
							? (payload) =>
									onSubmitItemOther({
										slotKey: question.slotKey,
										description: payload.description,
									})
							: undefined
					}
					onSkip={
						onSkipOption
							? (payload) => {
									answeredViaChipRef.current = true;
									onSkipOption(payload);
								}
							: undefined
					}
					referenceImages={referenceImages}
					onPickUnit={
						onPickUnit
							? (payload) => {
									answeredViaChipRef.current = true;
									onPickUnit(payload);
								}
							: undefined
					}
					onPickArea={
						onPickArea
							? (payload) => {
									answeredViaChipRef.current = true;
									onPickArea(payload);
								}
							: undefined
					}
					addressReturnPath={addressReturnPath}
					autoFocusFirstOption={answeredViaChipRef.current}
				/>
			) : null}
		</>
	);
}

interface ProcurementClarifyComposerProps {
	pending: boolean;

	value: string;
	onValueChange: (next: string) => void;
	onSubmit: (message: string) => void;

	maxLength?: number;
	placeholder?: string;
	validate?: (message: string) => string | null;

	variant?: "entry" | "thread";

	inputRef?: React.RefObject<HTMLTextAreaElement | null>;

	canStop?: boolean;

	stopState?: RunCancelState;

	onStop?: () => void;
}

export function ProcurementClarifyComposer({
	pending,
	value,
	onValueChange,
	onSubmit,
	maxLength = MAX_MESSAGE_LENGTH,
	placeholder,
	validate,
	variant = "thread",
	inputRef,
	canStop = false,
	stopState = { status: "idle" },
	onStop,
}: ProcurementClarifyComposerProps) {
	const t = useTranslations("procurementAssistant");
	const te = useTranslations("errors.procurement");
	const ut = useUiText();
	const [validationError, setValidationError] = React.useState<string | null>(
		null,
	);
	const draftLength = Array.from(value).length;
	const overLimit = draftLength > maxLength;
	const hasError = overLimit || Boolean(validationError);
	const canSend = Boolean(value.trim()) && !overLimit && !pending;
	const stopAnswered = stopState.status === "settled";
	const canPressStop =
		Boolean(onStop) &&
		canStop &&
		stopState.status !== "requesting" &&
		!stopAnswered;
	const stopNotice =
		stopState.status === "settled"
			? runCancelCopy(ut, stopState.disposition)
			: stopState.status === "error"
				? stopState.detail
				: null;
	const fallbackRef = React.useRef<HTMLTextAreaElement | null>(null);
	const textareaRef = inputRef ?? fallbackRef;
	React.useLayoutEffect(() => {
		void value;
		const textarea = textareaRef.current;
		if (!textarea) return;
		const resize = () => {
			if (!textarea.getClientRects().length) return;
			textarea.style.height = "auto";
			const maxHeight =
				Number.parseFloat(getComputedStyle(textarea).maxHeight) || 120;
			textarea.style.height = `${Math.min(textarea.scrollHeight, maxHeight)}px`;
		};
		resize();
		let previousWidth = textarea.clientWidth;
		const observer = new ResizeObserver(() => {
			if (previousWidth === textarea.clientWidth) return;
			previousWidth = textarea.clientWidth;
			resize();
		});
		observer.observe(textarea);
		return () => observer.disconnect();
	}, [textareaRef, value]);
	useComposerScroll(textareaRef, value);

	const submit = () => {
		if (!canSend) return;
		const message = value.trim();
		const error = validate?.(message) ?? null;
		if (error) {
			setValidationError(error);
			return;
		}
		setValidationError(null);
		onSubmit(message);
	};

	return (
		<>
			{hasError ? (
				<p
					id="procurement-clarify-error"
					className="thread-page__notice hawkr-agent-phase1__compose-alert"
					role="alert"
				>
					{overLimit
						? te("messageTooLongCount", {
								max: maxLength,
								count: draftLength,
							})
						: validationError}
				</p>
			) : null}

			{stopNotice ? (
				<p
					id="procurement-clarify-stop-status"
					data-testid="agent-stop-status"
					className={
						stopState.status === "error"
							? "thread-page__notice hawkr-agent-phase1__compose-alert"
							: "thread-page__notice"
					}
					role="status"
				>
					{stopNotice}
				</p>
			) : null}

			<form
				className="thread-page__compose"
				data-composer-variant={variant}
				onSubmit={(event) => {
					event.preventDefault();
					submit();
				}}
			>
				<div className="thread-page__field">
					<label htmlFor="procurement-clarify-input" className="sr-only">
						採購需求輸入
					</label>
					<textarea
						id="procurement-clarify-input"
						ref={textareaRef}
						className="hawkr-agent-composer__input"
						wrap="soft"
						enterKeyHint="send"
						value={value}
						onChange={(event) => {
							onValueChange(event.currentTarget.value);
							setValidationError(null);
						}}
						onKeyDown={(event) => {
							if (
								event.key !== "Enter" ||
								event.shiftKey ||
								event.nativeEvent.isComposing
							)
								return;
							event.preventDefault();
							submit();
						}}
						placeholder={
							pending
								? PENDING_PLACEHOLDER
								: (placeholder ?? t("composerExample"))
						}
						title="按 Enter 送出，Shift + Enter 換行"
						rows={1}
						maxLength={maxLength}
						aria-invalid={hasError ? "true" : undefined}
						aria-describedby={
							hasError ? "procurement-clarify-error" : undefined
						}
						disabled={pending}
					/>
					{pending ? (
						<>
							<Button
								type="button"
								data-testid="agent-stop-run"
								variant="bordered"
								color="danger"
								size="md"
								disabled={!canPressStop}
								isLoading={stopState.status === "requesting"}
								loadingLabel="停止中"
								onClick={onStop}
								className="min-h-11 min-w-11 shrink-0"
								title={canStop ? undefined : te("stopUnavailable")}
								aria-describedby={
									canStop ? undefined : "procurement-clarify-stop-hint"
								}
							>
								停止處理
							</Button>
							{canStop ? null : (
								<span id="procurement-clarify-stop-hint" className="sr-only">
									{te("stopUnavailable")}
								</span>
							)}
						</>
					) : null}
					<SendButton
						type="submit"
						disabled={!canSend}
						loading={pending}
						ariaLabel="送出"
					/>
				</div>
			</form>
		</>
	);
}

"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { DatePicker, Input, Textarea } from "@/components/ui";
import Button from "@/components/ui/Button";
import {
	inputWrapperClasses,
	TEXTAREA_RESET,
} from "@/components/ui/inputWrapperClasses";
import SendButton from "@/features/messages/components/SendButton";
import { taipeiParts } from "@/lib/date/taipei";
import { useErrorRefText } from "@/lib/i18n/ui-text";
import { answerMaxLength, validateFreeTextAnswer } from "./answer-validation";
import DeliveryAreaPicker from "./DeliveryAreaPicker";
import HawkrAgentMark from "./HawkrAgentMark";
import ReferenceImagesField from "./ReferenceImagesField";
import { questionHasUnitOptions } from "./session-logic";
import type { ClarifyQuestion, DeliveryArea } from "./types";
import type { ReferenceImageDraft } from "./useReferenceImageDraft";

interface ClarifyQuestionCardProps {
	question: ClarifyQuestion;
	pending: boolean;
	onPick: (option: {
		slotKey: string;
		optionId: string;
		optionLabel: string;
	}) => void;

	onSubmitFreeText?: (freeText: string) => void;

	onSkip?: (payload: { slotKey: string; skip: true }) => void;

	referenceImages?: ReferenceImageDraft;

	onPickUnit?: (payload: {
		slotKey: string;
		unitOptionId: string;
		unitLabel: string;
		freeText?: string;
	}) => void;

	onSubmitItemOther?: (payload: { description: string }) => void;

	onPickArea?: (payload: {
		slotKey: string;
		deliveryArea: DeliveryArea;
		addressLabel: string;
	}) => void;

	addressReturnPath: string;

	autoFocusFirstOption?: boolean;
}

const QUESTION_INPUT_HINTS: Record<
	string,
	{
		placeholder?: string;
		placeholderKey?:
			| "placeholderItem"
			| "placeholderItemDisambiguation"
			| "placeholderUnit"
			| "placeholderSpec";
		inputMode?: React.ComponentProps<"textarea">["inputMode"];
	}
> = {
	item: { placeholderKey: "placeholderItem" },
	crop_disambiguation: { placeholderKey: "placeholderItemDisambiguation" },
	quantity: { placeholder: "例如：50（只填數字）", inputMode: "numeric" },
	unit: { placeholderKey: "placeholderUnit" },
	spec: { placeholderKey: "placeholderSpec" },
	budget_per_unit: {
		placeholder: "例如：800（只填數字）",
		inputMode: "numeric",
	},
	delivery_date: {
		placeholder: "例如：2026-08-20",
		inputMode: "numeric",
	},
};

const DATE_SLOT_KEY = "delivery_date";
const ADDRESS_SLOT_KEY = "delivery_address";

function taipeiIsoDate(offsetDays: number): string {
	const parts = taipeiParts(Date.now() + offsetDays * 24 * 60 * 60 * 1000);
	if (!parts) return "";
	const m = String(parts.month).padStart(2, "0");
	const d = String(parts.day).padStart(2, "0");
	return `${parts.year}-${m}-${d}`;
}

const DATE_MIN_OFFSET_DAYS = 0;

const DATE_MAX_OFFSET_DAYS = 365;

const CROP_DISAMBIGUATION_SLOT_KEY = "crop_disambiguation";
const ITEM_OTHER_OPTION_ID = "item-other";

function AddressHint() {
	return useTranslations("procurementAssistant")("deliveryAddressHint");
}

export default function ClarifyQuestionCard(props: ClarifyQuestionCardProps) {
	const questionKey = JSON.stringify(props.question);
	return <ClarifyQuestionForm key={questionKey} {...props} />;
}

function ClarifyQuestionForm({
	question,
	pending,
	onPick,
	onSubmitFreeText,
	onSkip,
	referenceImages,
	onPickUnit,
	onSubmitItemOther,
	onPickArea,
	addressReturnPath,
	autoFocusFirstOption = false,
}: ClarifyQuestionCardProps) {
	const firstOptionRef = React.useRef<HTMLButtonElement | null>(null);
	const firstUnitOptionRef = React.useRef<HTMLButtonElement | null>(null);
	const freeTextRef = React.useRef<HTMLTextAreaElement | null>(null);
	const itemOtherDescriptionRef = React.useRef<HTMLTextAreaElement | null>(
		null,
	);
	const [freeText, setFreeText] = React.useState("");
	const [freeTextError, setFreeTextError] = React.useState<string | null>(null);
	const [showCustomAnswer, setShowCustomAnswer] = React.useState(
		question.options.length === 0,
	);
	const t = useTranslations("procurementAssistant");
	const errorRefText = useErrorRefText();
	const hint = QUESTION_INPUT_HINTS[question.slotKey];
	const inputHint = {
		...hint,
		placeholder: hint?.placeholderKey
			? t(hint.placeholderKey)
			: (hint?.placeholder ?? "請輸入答案"),
	};
	const isDateQuestion = question.slotKey === DATE_SLOT_KEY;
	const isAddressQuestion = question.slotKey === ADDRESS_SLOT_KEY;
	const dateInputId = `clarify-free-text-${question.slotKey}`;
	const [fieldFocused, setFieldFocused] = React.useState(false);
	const images = question.slotKey === "spec" ? referenceImages : undefined;
	const hasNewImages = Boolean(images?.changed && images.images.length > 0);
	const canSubmitImagesOnly = hasNewImages && !freeText.trim();
	const canSubmitFreeText =
		question.allowFreeText &&
		(Boolean(freeText.trim()) || canSubmitImagesOnly) &&
		!images?.uploading &&
		!pending;

	const [showItemOtherForm, setShowItemOtherForm] = React.useState(false);
	const [itemOtherDescription, setItemOtherDescription] = React.useState("");
	const isCropDisambiguation =
		question.slotKey === CROP_DISAMBIGUATION_SLOT_KEY;
	const canRetryCropDescription =
		isCropDisambiguation && question.allowFreeText;
	const isItemOtherOnly =
		isCropDisambiguation &&
		!question.allowFreeText &&
		question.options.length === 1 &&
		question.options[0]?.optionId === ITEM_OTHER_OPTION_ID;
	const itemOtherDescriptionId = `clarify-item-other-description-${question.slotKey}`;
	const canSubmitItemOther =
		isCropDisambiguation && Boolean(itemOtherDescription.trim()) && !pending;

	const unitOptions = question.unitOptions ?? [];
	const hasUnitOptions = questionHasUnitOptions(question);
	const isCompoundQuantity = hasUnitOptions && question.allowFreeText;
	const isUnitFollowUp = hasUnitOptions && !question.allowFreeText;
	const quantityReady =
		!isCompoundQuantity ||
		validateFreeTextAnswer(question.slotKey, freeText) === null;

	React.useEffect(() => {
		if (!autoFocusFirstOption) return;
		const frame = requestAnimationFrame(() => {
			if (isItemOtherOnly) {
				itemOtherDescriptionRef.current?.focus();
				return;
			}
			if (question.options.length > 0) {
				firstOptionRef.current?.focus();
				return;
			}
			if (isDateQuestion) {
				document.getElementById(dateInputId)?.focus();
				return;
			}
			if (isUnitFollowUp) {
				firstUnitOptionRef.current?.focus();
				return;
			}
			freeTextRef.current?.focus();
		});
		return () => cancelAnimationFrame(frame);
	}, [
		autoFocusFirstOption,
		isItemOtherOnly,
		question.options.length,
		isDateQuestion,
		isUnitFollowUp,
		dateInputId,
	]);

	const submitFreeText = () => {
		if (isCompoundQuantity) return;
		const answer = freeText.trim();
		if (!canSubmitFreeText || !onSubmitFreeText) return;
		if (!answer) {
			onSubmitFreeText("");
			return;
		}
		const validationError = validateFreeTextAnswer(question.slotKey, answer);
		if (validationError) {
			setFreeTextError(errorRefText(validationError));
			return;
		}
		onSubmitFreeText(answer);
		setFreeText("");
		setFreeTextError(null);
	};

	const openCustomAnswer = () => {
		setShowCustomAnswer(true);
		requestAnimationFrame(() => freeTextRef.current?.focus());
	};

	const openItemOtherForm = () => {
		setShowItemOtherForm(true);
		requestAnimationFrame(() => itemOtherDescriptionRef.current?.focus());
	};

	const submitItemOther = () => {
		if (!canSubmitItemOther || !onSubmitItemOther) return;
		onSubmitItemOther({
			description: itemOtherDescription.trim(),
		});
		setShowItemOtherForm(false);
		setItemOtherDescription("");
	};

	return (
		<li className="hawkr-agent-question-row">
			<HawkrAgentMark
				label="Hawkr Agent"
				className="assistant-mark hawkr-agent-message-avatar hawkr-agent-message-avatar--agent"
			/>
			<section
				className="hawkr-agent-question-card"
				data-testid="clarify-question-card"
				data-crop-disambiguation={isCropDisambiguation || undefined}
				data-item-other-only={isItemOtherOnly || undefined}
				data-question-kind={
					isCompoundQuantity
						? "quantity-unit"
						: isUnitFollowUp
							? "unit"
							: question.options.length > 0
								? "choice"
								: "text"
				}
				aria-labelledby={`clarify-question-${question.slotKey}`}
			>
				<header className="hawkr-agent-question-card__head">
					<h2 id={`clarify-question-${question.slotKey}`}>
						{isItemOtherOnly ? "自訂採購品項" : question.prompt}
					</h2>
					<p>
						{isAddressQuestion ? (
							<AddressHint />
						) : isItemOtherOnly ? (
							question.prompt
						) : canRetryCropDescription ? (
							"選擇符合的品項，也可以補充名稱或規格重新查找。"
						) : isCropDisambiguation ? (
							"選擇最接近的分類，或自行填寫品項。"
						) : isCompoundQuantity ? (
							"先輸入數量，再選擇單位。"
						) : isUnitFollowUp ? (
							"選擇這批貨要用的單位。"
						) : question.options.length > 0 ? (
							"選擇最接近的答案，也可以直接輸入。"
						) : onSkip ? (
							"在下方輸入答案，或選擇跳過。"
						) : (
							"在下方輸入答案。"
						)}
					</p>
				</header>

				{isAddressQuestion ? (
					<div className="hawkr-agent-question-card__controls">
						<DeliveryAreaPicker
							pending={pending || !onPickArea}
							returnPath={addressReturnPath}
							autoFocus={autoFocusFirstOption}
							onPick={(deliveryArea, addressLabel) =>
								onPickArea?.({
									slotKey: question.slotKey,
									deliveryArea,
									addressLabel,
								})
							}
						/>
					</div>
				) : question.options.length > 0 ||
					question.allowFreeText ||
					onSkip ||
					hasUnitOptions ? (
					<div className="hawkr-agent-question-card__controls">
						{question.options.length > 0 && !isItemOtherOnly ? (
							<fieldset
								className="hawkr-agent-question-card__options"
								aria-label="回答選項"
							>
								{question.options.map((option, index) => {
									const isItemOtherOption =
										isCropDisambiguation &&
										option.optionId === ITEM_OTHER_OPTION_ID;
									return (
										<button
											key={option.optionId}
											ref={index === 0 ? firstOptionRef : undefined}
											type="button"
											disabled={pending}
											onClick={() => {
												if (isItemOtherOption) {
													openItemOtherForm();
													return;
												}
												onPick({
													slotKey: question.slotKey,
													optionId: option.optionId,
													optionLabel: option.label,
												});
											}}
											aria-expanded={
												isItemOtherOption ? showItemOtherForm : undefined
											}
											aria-controls={
												isItemOtherOption ? itemOtherDescriptionId : undefined
											}
											className="hawkr-agent-question-card__option"
											data-selected={
												(isItemOtherOption && showItemOtherForm) || undefined
											}
										>
											<span>{option.label}</span>
											<span className="hawkr-agent-question-card__option-mark">
												<AppIcon name="check" size={16} aria-hidden="true" />
											</span>
										</button>
									);
								})}
								{question.options.length > 0 &&
								question.allowFreeText &&
								!isCropDisambiguation ? (
									<button
										type="button"
										disabled={pending}
										onClick={openCustomAnswer}
										className="hawkr-agent-question-card__option hawkr-agent-question-card__option--other"
										aria-expanded={showCustomAnswer}
										aria-controls={`clarify-free-text-${question.slotKey}`}
									>
										<span>{showCustomAnswer ? "自行輸入" : "其他…"}</span>
										<AppIcon name="edit" size={18} aria-hidden="true" />
									</button>
								) : null}
							</fieldset>
						) : null}

						{(showCustomAnswer || canRetryCropDescription) &&
						question.allowFreeText ? (
							<>
								<form
									className={[
										"hawkr-agent-question-card__free-text-form",
										question.options.length > 0
											? "hawkr-agent-question-card__free-text-form--custom"
											: "",
										isDateQuestion
											? "hawkr-agent-question-card__free-text-form--bare"
											: inputWrapperClasses({
													variant: "bordered",
													size: "lg",
													focused: fieldFocused,
													invalid: Boolean(freeTextError),
													disabled: pending || !onSubmitFreeText,
													floating: false,
													textarea: false,
												}),
									]
										.filter(Boolean)
										.join(" ")}
									onFocus={() => setFieldFocused(true)}
									onBlur={() => setFieldFocused(false)}
									onSubmit={(event) => {
										event.preventDefault();
										submitFreeText();
									}}
								>
									<label
										htmlFor={`clarify-free-text-${question.slotKey}`}
										className="sr-only"
									>
										{canRetryCropDescription
											? "重新描述品項"
											: `${question.prompt}的答案`}
									</label>
									{isDateQuestion ? (
										<DatePicker
											id={dateInputId}
											className="hawkr-agent-question-card__date"
											variant="bordered"
											size="lg"
											value={freeText}
											onChange={(next) => {
												setFreeText(next);
												setFreeTextError(null);
											}}
											minDate={taipeiIsoDate(DATE_MIN_OFFSET_DAYS)}
											maxDate={taipeiIsoDate(DATE_MAX_OFFSET_DAYS)}
											placeholder={inputHint.placeholder}
											disabled={pending || !onSubmitFreeText}
											isInvalid={Boolean(freeTextError)}
										/>
									) : (
										<textarea
											id={`clarify-free-text-${question.slotKey}`}
											data-slot="textarea"
											className={TEXTAREA_RESET}
											ref={freeTextRef}
											value={freeText}
											onChange={(event) => {
												setFreeText(event.currentTarget.value);
												setFreeTextError(null);
											}}
											onKeyDown={(event) => {
												if (
													event.key !== "Enter" ||
													event.shiftKey ||
													event.nativeEvent.isComposing
												)
													return;
												event.preventDefault();
												submitFreeText();
											}}
											placeholder={inputHint.placeholder}
											inputMode={inputHint.inputMode}
											autoComplete="off"
											aria-invalid={freeTextError ? "true" : undefined}
											aria-describedby={
												freeTextError
													? `clarify-free-text-error-${question.slotKey}`
													: undefined
											}
											rows={1}
											maxLength={answerMaxLength(question.slotKey)}
											disabled={pending || !onSubmitFreeText}
										/>
									)}
									{!isCompoundQuantity ? (
										<SendButton
											type="submit"
											disabled={!canSubmitFreeText || !onSubmitFreeText}
											loading={pending}
											ariaLabel={
												canRetryCropDescription ? "重新搜尋品項" : "送出答案"
											}
											className="hawkr-agent-question-card__free-text-send"
										/>
									) : null}
								</form>
								{freeTextError ? (
									<p
										id={`clarify-free-text-error-${question.slotKey}`}
										className="hawkr-agent-question-card__input-error"
										role="alert"
									>
										{freeTextError}
									</p>
								) : null}
							</>
						) : null}

						{showItemOtherForm || isItemOtherOnly ? (
							<form
								className="hawkr-agent-question-card__crop-form"
								aria-label="自訂採購品項"
								onSubmit={(event) => {
									event.preventDefault();
									submitItemOther();
								}}
							>
								<Textarea
									ref={itemOtherDescriptionRef}
									id={itemOtherDescriptionId}
									label="品項描述"
									placeholder={t("placeholderItemDescription")}
									variant="bordered"
									size="md"
									minRows={3}
									description={
										<span className="hawkr-agent-question-card__crop-description-meta">
											<span>可補充品種、規格或用途</span>
											<span aria-hidden="true">
												{itemOtherDescription.length} /{" "}
												{answerMaxLength("item")}
											</span>
										</span>
									}
									value={itemOtherDescription}
									onChange={(event) =>
										setItemOtherDescription(event.currentTarget.value)
									}
									disabled={pending || !onSubmitItemOther}
									maxLength={answerMaxLength("item")}
								/>
								<div className="hawkr-agent-question-card__crop-actions">
									<Button
										type="submit"
										size="lg"
										disabled={!canSubmitItemOther || !onSubmitItemOther}
										isLoading={pending}
										loadingLabel="送出中…"
										endContent={
											<AppIcon
												name="arrow-right"
												size={18}
												aria-hidden="true"
											/>
										}
										className="hawkr-agent-question-card__crop-submit"
									>
										確認品項
									</Button>
								</div>
							</form>
						) : null}

						{hasUnitOptions && onPickUnit ? (
							<fieldset
								className="hawkr-agent-question-card__options hawkr-agent-question-card__options--units"
								aria-label="選擇單位"
							>
								{unitOptions.map((option, index) => (
									<button
										key={option.optionId}
										ref={index === 0 ? firstUnitOptionRef : undefined}
										type="button"
										disabled={pending || !quantityReady}
										onClick={() =>
											onPickUnit({
												slotKey: question.slotKey,
												unitOptionId: option.optionId,
												unitLabel: option.label,
												freeText: isCompoundQuantity
													? freeText.trim()
													: undefined,
											})
										}
										className="hawkr-agent-question-card__option hawkr-agent-question-card__option--unit"
									>
										{option.label}
									</button>
								))}
							</fieldset>
						) : null}

						{images ? (
							<ReferenceImagesField
								value={images.images}
								onChange={images.setImages}
								onUploadingChange={images.setUploading}
								disabled={pending}
							/>
						) : null}

						{onSkip ? (
							<footer className="hawkr-agent-question-card__footer">
								<span>這題之後也可以再補充</span>
								<button
									type="button"
									disabled={pending || images?.uploading || hasNewImages}
									onClick={() =>
										onSkip({ slotKey: question.slotKey, skip: true })
									}
									className="hawkr-agent-question-card__skip"
								>
									跳過
								</button>
							</footer>
						) : null}
					</div>
				) : null}
			</section>
		</li>
	);
}

"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { createPortal } from "react-dom";
import { wrapTabFocus } from "@/lib/a11y/focusable";
import { setInertOutside } from "@/lib/a11y/inert";
import { acquireBodyScrollLock } from "@/lib/browser/body-scroll-lock";
import { floatingContainerFor } from "@/lib/browser/floating-container";
import { cn } from "@/lib/utils/cn";
import { CalendarMonth, type WeekStartsOn } from "./CalendarMonth";
import { Input } from "./Input";
import { CONTROL_RESET, inputWrapperClasses } from "./inputWrapperClasses";

type DateGranularity = "date" | "date-time";
type DatePickerVariant = "flat" | "bordered" | "faded" | "underlined";
type DatePickerSize = "sm" | "md" | "lg";
type DateYearMode = "gregorian" | "minguo";

interface DatePickerProps {
	value?: string;
	onChange?: (value: string) => void;
	granularity?: DateGranularity;
	yearMode?: DateYearMode;
	label?: React.ReactNode;
	description?: React.ReactNode;
	errorMessage?: React.ReactNode;
	placeholder?: string;
	minDate?: string;
	maxDate?: string;
	variant?: DatePickerVariant;
	size?: DatePickerSize;
	floatingLabel?: boolean;
	isRequired?: boolean;
	isInvalid?: boolean;
	disabled?: boolean;
	id?: string;
	name?: string;
	className?: string;
	locale?: string;
	weekStartsOn?: WeekStartsOn;
	onInvalidChange?: (invalid: boolean) => void;
}

const TAIWAN_WEEKDAYS = ["日", "一", "二", "三", "四", "五", "六"];

function parseDate(value: string | undefined): Date | undefined {
	if (!value) return undefined;
	const datePart = value.split("T")[0];
	const [y, m, d] = datePart.split("-").map((s) => Number.parseInt(s, 10));
	if (!y || !m || !d) return undefined;
	const dt = new Date(y, m - 1, d);
	if (Number.isNaN(dt.getTime())) return undefined;
	return dt;
}

function formatDateIso(d: Date): string {
	const y = d.getFullYear();
	const m = String(d.getMonth() + 1).padStart(2, "0");
	const day = String(d.getDate()).padStart(2, "0");
	return `${y}-${m}-${day}`;
}

function isSameCalendarDate(
	d: Date,
	y: number,
	m: number,
	day: number,
): boolean {
	return d.getFullYear() === y && d.getMonth() === m - 1 && d.getDate() === day;
}

function parseCompactDateParts(
	compact: string,
	yearMode: DateYearMode,
): number[] | null {
	if (/^\d{8}$/.test(compact)) {
		return [
			Number.parseInt(compact.slice(0, 4), 10),
			Number.parseInt(compact.slice(4, 6), 10),
			Number.parseInt(compact.slice(6, 8), 10),
		];
	}
	if (yearMode === "minguo" && /^\d{7}$/.test(compact)) {
		return [
			Number.parseInt(compact.slice(0, 3), 10),
			Number.parseInt(compact.slice(3, 5), 10),
			Number.parseInt(compact.slice(5, 7), 10),
		];
	}
	if (yearMode === "minguo" && /^\d{6}$/.test(compact)) {
		return [
			Number.parseInt(compact.slice(0, 2), 10),
			Number.parseInt(compact.slice(2, 4), 10),
			Number.parseInt(compact.slice(4, 6), 10),
		];
	}
	return null;
}

function parseManualDateInput(
	input: string,
	yearMode: DateYearMode,
): string | null {
	const trimmed = input.trim();
	if (!trimmed) return "";

	const compact = trimmed.replace(/\D/g, "");
	let parts: number[] | null = null;
	if (/^\d+$/.test(trimmed)) {
		parts = parseCompactDateParts(compact, yearMode);
	} else {
		const tokens = trimmed.match(/\d+/g);
		if (tokens && tokens.length >= 3) {
			parts = tokens.slice(0, 3).map((token) => Number.parseInt(token, 10));
		}
	}
	if (!parts) return null;
	let [year, month, day] = parts;
	if (yearMode === "minguo" && year > 0 && year < 1000) {
		year += 1911;
	}
	if (!year || year < 1000 || !month || !day) return null;
	const candidate = new Date(year, month - 1, day);
	if (
		Number.isNaN(candidate.getTime()) ||
		!isSameCalendarDate(candidate, year, month, day)
	) {
		return null;
	}
	return formatDateIso(candidate);
}

function isWithinDateBounds(
	iso: string,
	minDate?: string,
	maxDate?: string,
): boolean {
	const date = parseDate(iso);
	const min = parseDate(minDate);
	const max = parseDate(maxDate);
	if (!date) return false;
	if (min && date < min) return false;
	if (max && date > max) return false;
	return true;
}

function splitDateTime(value: string | undefined) {
	if (!value) return { datePart: "", timePart: "" };
	const [datePart = "", timePartRaw = ""] = value.split("T");
	return { datePart, timePart: timePartRaw.slice(0, 5) };
}

function formatYear(year: number, yearMode: DateYearMode): string {
	if (yearMode === "minguo") return String(year - 1911).padStart(3, "0");
	return String(year);
}

function formatDisplay(
	value: string,
	granularity: DateGranularity,
	yearMode: DateYearMode,
): string {
	const date = parseDate(value);
	if (!date) return "";
	const y = formatYear(date.getFullYear(), yearMode);
	const m = String(date.getMonth() + 1).padStart(2, "0");
	const d = String(date.getDate()).padStart(2, "0");
	if (granularity === "date-time") {
		const { timePart } = splitDateTime(value);
		return timePart ? `${y}/${m}/${d} ${timePart}` : `${y}/${m}/${d}`;
	}
	return `${y}/${m}/${d}`;
}

const CalendarIcon = () => (
	<svg
		width="18"
		height="18"
		viewBox="0 0 24 24"
		fill="none"
		stroke="currentColor"
		strokeWidth="1.6"
		strokeLinecap="round"
		strokeLinejoin="round"
		aria-hidden="true"
	>
		<rect x="3.5" y="5" width="17" height="15" rx="2.5" />
		<path d="M3.5 10h17" />
		<path d="M8 3v4" />
		<path d="M16 3v4" />
	</svg>
);

export function DatePicker({
	value = "",
	onChange,
	granularity = "date",
	yearMode = "gregorian",
	label,
	description,
	errorMessage,
	placeholder,
	minDate,
	maxDate,
	variant = "bordered",
	size = "md",
	floatingLabel = true,
	isRequired,
	isInvalid,
	disabled,
	id,
	name,
	className,
	locale = "zh-TW",
	weekStartsOn = 0,
	onInvalidChange,
}: DatePickerProps) {
	const [open, setOpen] = React.useState(false);
	const rootRef = React.useRef<HTMLDivElement>(null);
	const popoverRef = React.useRef<HTMLDivElement>(null);
	const inputRef = React.useRef<HTMLInputElement>(null);
	const generatedId = React.useId();
	const popoverId = `${id ?? generatedId}-calendar`;

	const returnFocusRef = React.useRef(false);

	const [autoFocusDay, setAutoFocusDay] = React.useState(false);
	const [timeFocused, setTimeFocused] = React.useState(false);
	const te = useTranslations("errors.date");
	const [manualError, setManualError] = React.useState<
		"format" | "outOfRange" | null
	>(null);
	React.useEffect(() => {
		onInvalidChange?.(manualError !== null);
	}, [manualError, onInvalidChange]);

	const [desktopPos, setDesktopPos] = React.useState<{
		left: number;
		top: number;
	} | null>(null);

	const [isMobile, setIsMobile] = React.useState(false);
	React.useEffect(() => {
		const mql = window.matchMedia("(max-width: 768px)");
		const sync = () => setIsMobile(mql.matches);
		sync();
		mql.addEventListener("change", sync);
		return () => mql.removeEventListener("change", sync);
	}, []);

	const { datePart, timePart } = splitDateTime(value);
	const selectedDate = parseDate(datePart);
	const displayValue = formatDisplay(value, granularity, yearMode);
	const [draftValue, setDraftValue] = React.useState(displayValue);
	const [editing, setEditing] = React.useState(false);
	const datePlaceholder = yearMode === "minguo" ? "YYY/MM/DD" : "YYYY/MM/DD";
	const placeholderText =
		placeholder ??
		(granularity === "date-time"
			? `${datePlaceholder} HH:mm`
			: datePlaceholder);

	React.useEffect(() => {
		if (!editing && manualError === null) setDraftValue(displayValue);
	}, [displayValue, editing, manualError]);

	const closeCalendar = React.useCallback((returnFocus = true) => {
		returnFocusRef.current = returnFocus;
		setAutoFocusDay(false);
		setOpen(false);
	}, []);

	React.useEffect(() => {
		if (!open) return;
		const onClick = (e: MouseEvent) => {
			const target = e.target as Node;
			if (rootRef.current?.contains(target)) return;
			if (popoverRef.current?.contains(target)) return;
			const focusWasInside = popoverRef.current?.contains(
				document.activeElement,
			);
			closeCalendar(Boolean(focusWasInside));
		};
		const onKey = (e: KeyboardEvent) => {
			if (e.key === "Escape") closeCalendar(true);
		};
		document.addEventListener("mousedown", onClick);
		document.addEventListener("keydown", onKey);
		return () => {
			document.removeEventListener("mousedown", onClick);
			document.removeEventListener("keydown", onKey);
		};
	}, [open, closeCalendar]);

	React.useEffect(() => {
		if (!open || !isMobile) return;
		const releaseScroll = acquireBodyScrollLock();
		const releaseInert = setInertOutside();
		return () => {
			releaseInert();
			releaseScroll();
		};
	}, [open, isMobile]);

	React.useEffect(() => {
		if (open) return;
		if (!returnFocusRef.current) return;
		returnFocusRef.current = false;
		inputRef.current?.focus({ preventScroll: true });
	}, [open]);

	const DESKTOP_POPOVER_MIN_WIDTH = 288;
	const VIEWPORT_EDGE = 12;

	const repositionDesktop = React.useCallback((): boolean => {
		const rect = rootRef.current?.getBoundingClientRect();
		if (!rect) return false;
		if (rect.bottom < 0 || rect.top > window.innerHeight) return false;
		const width = Math.max(
			popoverRef.current?.offsetWidth ?? 0,
			DESKTOP_POPOVER_MIN_WIDTH,
		);
		setDesktopPos({
			left: Math.max(VIEWPORT_EDGE, rect.right - width),
			top: rect.bottom + 6,
		});
		return true;
	}, []);

	React.useLayoutEffect(() => {
		if (!open || isMobile || !desktopPos) return;
		const height = popoverRef.current?.offsetHeight ?? 0;
		if (!height) return;
		if (desktopPos.top + height <= window.innerHeight - VIEWPORT_EDGE) return;
		const rect = rootRef.current?.getBoundingClientRect();
		if (!rect) return;
		const flipped = rect.top - height - 6;
		if (flipped < VIEWPORT_EDGE) return;
		setDesktopPos({ left: desktopPos.left, top: flipped });
	}, [open, isMobile, desktopPos]);

	React.useLayoutEffect(() => {
		if (!open || isMobile) return;
		repositionDesktop();
	}, [open, isMobile, repositionDesktop]);

	React.useEffect(() => {
		if (!open || isMobile) return;
		const sync = () => {
			if (!repositionDesktop()) setOpen(false);
		};
		window.addEventListener("scroll", sync, true);
		window.addEventListener("resize", sync);
		return () => {
			window.removeEventListener("scroll", sync, true);
			window.removeEventListener("resize", sync);
		};
	}, [open, isMobile, repositionDesktop]);

	const openCalendar = (focusDay = false) => {
		if (disabled) return;
		setAutoFocusDay(focusDay || isMobile);
		setOpen(true);
	};

	const toggle = () => {
		if (disabled) return;
		if (open) closeCalendar(true);
		else openCalendar(true);
	};

	const commitManualInput = React.useCallback(
		(raw: string, closePopover = false) => {
			const iso = parseManualDateInput(raw, yearMode);
			if (iso === "") {
				setManualError(null);
				onChange?.("");
				setDraftValue("");
				if (closePopover) closeCalendar(false);
				return;
			}
			if (!iso) {
				setManualError("format");
				setDraftValue(raw);
				return;
			}
			if (!isWithinDateBounds(iso, minDate, maxDate)) {
				setManualError("outOfRange");
				setDraftValue(raw);
				return;
			}
			setManualError(null);
			const nextValue =
				granularity === "date-time" ? `${iso}T${timePart || "00:00"}` : iso;
			onChange?.(nextValue);
			setDraftValue(formatDisplay(nextValue, granularity, yearMode));
			if (closePopover) closeCalendar(false);
		},
		[
			closeCalendar,
			granularity,
			maxDate,
			minDate,
			onChange,
			timePart,
			yearMode,
		],
	);

	const handleSelectDate = (next: Date) => {
		setManualError(null);
		const iso = formatDateIso(next);
		if (granularity === "date-time") {
			const time = timePart || "00:00";
			onChange?.(`${iso}T${time}`);
			setDraftValue(formatDisplay(`${iso}T${time}`, granularity, yearMode));
		} else {
			onChange?.(iso);
			setDraftValue(formatDisplay(iso, granularity, yearMode));
			closeCalendar(true);
		}
	};

	const handleTimeChange = (nextTime: string) => {
		const base = datePart || formatDateIso(new Date());
		onChange?.(`${base}T${nextTime || "00:00"}`);
	};

	const handleClear = () => {
		setManualError(null);
		onChange?.("");
		closeCalendar(true);
	};

	const handleApply = () => closeCalendar(true);

	const ariaLabel = typeof label === "string" && label ? label : "日期選擇器";

	const popoverNode = open ? (
		<>
			<button
				type="button"
				className="hkui-datepicker__scrim"
				aria-label="關閉日期選擇"
				onClick={() => closeCalendar(true)}
			/>

			<div
				ref={popoverRef}
				id={popoverId}
				className="hkui-datepicker__popover"
				data-portalled={isMobile ? undefined : "desktop"}
				style={isMobile ? undefined : (desktopPos ?? { visibility: "hidden" })}
				role="dialog"
				aria-modal={isMobile ? true : undefined}
				aria-label={ariaLabel}
				onKeyDown={(e) => {
					if (e.key !== "Tab") return;
					const root = popoverRef.current;
					if (root) wrapTabFocus(e, root);
				}}
			>
				<CalendarMonth
					className={
						yearMode === "minguo" ? "hkui-calendar--minguo-picker" : undefined
					}
					locale={locale}
					weekStartsOn={weekStartsOn}
					weekdayLabels={TAIWAN_WEEKDAYS}
					selectedDate={selectedDate}
					minDate={parseDate(minDate)}
					maxDate={parseDate(maxDate)}
					yearDisplayMode={yearMode}
					showTaiwanYearFlag={yearMode === "minguo"}
					titleAs="p"
					autoFocusDay={autoFocusDay}
					onSelectDate={handleSelectDate}
				/>
				{granularity === "date-time" && (
					<div className="hkui-datepicker__time">
						<label htmlFor={`${id ?? "hkui-dp"}-time`}>時間</label>

						<div
							className={inputWrapperClasses({
								variant,
								size,
								focused: timeFocused,
								invalid: false,
								disabled: Boolean(disabled),
								floating: false,
								wrapperClassName: "flex-1",
							})}
						>
							<input
								id={`${id ?? "hkui-dp"}-time`}
								type="time"
								className={CONTROL_RESET}
								data-slot="control"
								value={timePart}
								disabled={disabled}
								onFocus={() => setTimeFocused(true)}
								onBlur={() => setTimeFocused(false)}
								onChange={(e) => handleTimeChange(e.target.value)}
							/>
						</div>
					</div>
				)}
				<div className="hkui-datepicker__footer">
					<button
						type="button"
						className="hkui-datepicker__action hkui-datepicker__action--ghost"
						onClick={handleClear}
					>
						清除
					</button>
					<button
						type="button"
						className="hkui-datepicker__action hkui-datepicker__action--primary"
						onClick={handleApply}
					>
						完成
					</button>
				</div>
			</div>
		</>
	) : null;

	return (
		<div
			ref={rootRef}
			className={cn("hkui-datepicker", open && "is-open", className)}
		>
			<Input
				ref={inputRef}
				id={id}
				label={label}
				description={description}
				errorMessage={manualError ? te(manualError) : errorMessage}
				variant={variant}
				size={size}
				floatingLabel={floatingLabel}
				isRequired={isRequired}
				isInvalid={isInvalid || manualError !== null}
				disabled={disabled}
				value={draftValue}
				placeholder={placeholderText}
				inputMode="numeric"
				autoComplete="off"
				onClick={() => openCalendar()}
				onFocus={() => setEditing(true)}
				onBlur={(e) => {
					setEditing(false);
					commitManualInput(e.currentTarget.value);
				}}
				onChange={(e) => {
					setDraftValue(e.target.value);
					if (manualError !== null) setManualError(null);
				}}
				onKeyDown={(e) => {
					if (e.key === "Enter") {
						e.preventDefault();
						setEditing(false);
						commitManualInput(e.currentTarget.value, true);
					} else if (e.key === "Escape") {
						setDraftValue(displayValue);
						setManualError(null);
						setEditing(false);
						closeCalendar(false);
					} else if (e.key === "ArrowDown" && !open) {
						e.preventDefault();
						openCalendar(true);
					}
				}}
				aria-haspopup="dialog"
				aria-controls={open ? popoverId : undefined}
				endContent={
					<button
						type="button"
						className="hkui-datepicker__trigger"
						onClick={(e) => {
							e.stopPropagation();
							toggle();
						}}
						disabled={disabled}
						aria-label="開啟日期選擇"
						aria-haspopup="dialog"
						aria-expanded={open}
						aria-controls={open ? popoverId : undefined}
					>
						<CalendarIcon />
					</button>
				}
			/>
			{name && <input type="hidden" name={name} value={value} />}

			{popoverNode && typeof document !== "undefined"
				? createPortal(popoverNode, floatingContainerFor(rootRef.current))
				: popoverNode}
		</div>
	);
}

export type { DateGranularity, DatePickerProps };

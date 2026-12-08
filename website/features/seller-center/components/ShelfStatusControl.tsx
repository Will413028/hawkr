"use client";

import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";
import Button from "@/components/ui/Button";
import { cn } from "@/lib/utils/cn";

export type ShelfState = "active" | "off" | "review" | "draft";

export function resolveShelfState(status?: string | number): ShelfState {
	const k = status == null ? "" : String(status);
	switch (k) {
		case "4004":
		case "1":
			return "active";
		case "4003":
		case "2":
			return "off";
		case "4002":
		case "3":
			return "review";
		default:
			return "draft";
	}
}

const STATE_TO_CODE: Record<ShelfState, "4001" | "4002" | "4003" | "4004"> = {
	draft: "4001",
	review: "4002",
	off: "4003",
	active: "4004",
};

export function resolveStatusCode(
	status?: string | number,
): "4001" | "4002" | "4003" | "4004" {
	return STATE_TO_CODE[resolveShelfState(status)];
}

export function shelfToggleTarget(state: ShelfState): "4003" | "4004" | null {
	if (state === "active") return "4003";
	if (state === "off" || state === "draft") return "4004";
	return null;
}

type Tone = {
	fg: string;

	bg: string;

	hover: string;
};

const TONE: Record<ShelfState, Tone> = {
	active: {
		fg: "text-[var(--hkui-success-700)]",
		bg: "bg-[var(--hkui-success-50)]",
		hover: "hover:bg-[var(--hkui-success-100)]",
	},
	off: {
		fg: "text-[var(--hkui-foreground-muted)]",
		bg: "bg-[var(--hkui-default-100)]",
		hover: "hover:bg-[var(--hkui-default-200)]",
	},
	review: {
		fg: "text-[var(--hkui-info-700)]",
		bg: "bg-[var(--hkui-info-50)]",
		hover: "hover:bg-[var(--hkui-info-100)]",
	},
	draft: {
		fg: "text-[var(--hkui-secondary-700)]",
		bg: "bg-[var(--hkui-secondary-50)]",
		hover: "hover:bg-[var(--hkui-secondary-100)]",
	},
};

type Solid = { fg: string; bg: string; hover: string };

const SOLID: Partial<Record<ShelfState, Solid>> = {
	active: {
		fg: "text-[var(--color-neutral-whisper)]",
		bg: "bg-[color-mix(in_srgb,var(--hkui-success)_80%,transparent)]",
		hover:
			"hover:bg-[color-mix(in_srgb,var(--hkui-success-600)_80%,transparent)]",
	},
	off: {
		fg: "text-[var(--color-neutral-ink)]",
		bg: "bg-[color-mix(in_srgb,var(--hkui-warning)_80%,transparent)]",
		hover:
			"hover:bg-[color-mix(in_srgb,var(--hkui-warning-600)_80%,transparent)]",
	},
};

const LABEL: Record<ShelfState, string> = {
	active: "上架中",
	off: "下架中",
	review: "審核中",
	draft: "草稿",
};

function toggleHint(state: ShelfState, label: string): string {
	const target = shelfToggleTarget(state);
	if (target === "4004") return "點擊上架，開始販售";
	if (target === "4003") return "點擊下架，暫停販售";
	return label;
}

const SHELF_GLYPH: Record<ShelfState, AppIconName> = {
	active: "arrow-up",
	off: "arrow-down",
	review: "clock",
	draft: "document",
};

export interface ShelfStatusControlProps {
	status?: string | number;

	statusLabel?: string;

	variant?: "cta" | "icon";
	size?: "sm" | "md";

	busy?: boolean;

	onToggle?: (target: "4003" | "4004") => void;
	className?: string;
}

export default function ShelfStatusControl({
	status,
	statusLabel,
	variant = "cta",
	size = "sm",
	busy = false,
	onToggle,
	className,
}: ShelfStatusControlProps) {
	const state = resolveShelfState(status);
	const label = statusLabel || LABEL[state];
	const tone = TONE[state];
	const target = shelfToggleTarget(state);
	const interactive = Boolean(onToggle) && target !== null;

	const solid = variant === "cta" ? SOLID[state] : undefined;
	const fgClass = solid?.fg ?? tone.fg;
	const bgClass = solid?.bg ?? tone.bg;
	const hoverClass = solid?.hover ?? tone.hover;

	const dims =
		variant === "icon"
			? size === "md"
				? "size-9"
				: "size-8"
			: size === "md"
				? "h-9 gap-1.5 px-3 text-sm"
				: "h-8 gap-1.5 px-2.5 text-xs";

	const glyphSize = size === "md" ? 18 : 16;

	const base = cn(
		"inline-flex select-none items-center justify-center rounded-full font-semibold whitespace-nowrap align-middle",
		"[font-family:var(--hkui-font-sans)] transition-[background,color,box-shadow,transform,opacity] duration-200 ease-[var(--hkui-ease)]",
		"shelf-status-control",
		`shelf-status-control--${variant}`,
		`shelf-status-control--${state}`,
		interactive && "shelf-status-control--interactive",
		dims,
		fgClass,
		bgClass,
		interactive &&
			cn(
				hoverClass,
				"cursor-pointer active:scale-[0.98]",
				"focus-visible:!outline-none focus-visible:![box-shadow:var(--hkui-focus-ring)]",
			),
		className,
	);

	const glyph = (
		<span
			className="inline-flex shrink-0 items-center justify-center"
			style={{ width: glyphSize, height: glyphSize }}
			aria-hidden="true"
		>
			<AppIcon name={SHELF_GLYPH[state]} size={glyphSize} />
		</span>
	);

	if (!interactive) {
		const iconA11y =
			variant === "icon" ? ({ role: "img", "aria-label": label } as const) : {};
		return (
			<span className={base} {...iconA11y}>
				{glyph}
				{variant === "cta" && <span>{label}</span>}
			</span>
		);
	}

	const hint = toggleHint(state, label);
	const pendingLabel = target === "4004" ? "上架商品中…" : "下架商品中…";
	return (
		<span className="shelf-status-control-tooltip" data-tooltip={hint}>
			<Button
				type="button"
				variant="light"
				color="default"
				size="sm"
				isIconOnly={variant === "icon"}
				className={base}
				disabled={busy}
				isLoading={busy}
				loadingLabel={pendingLabel}
				aria-pressed={state === "active"}
				aria-label={busy ? pendingLabel : hint}
				onClick={() => target && onToggle?.(target)}
			>
				{glyph}
				{variant === "cta" && <span>{label}</span>}
			</Button>
		</span>
	);
}

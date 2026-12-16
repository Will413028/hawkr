import type { CSSProperties } from "react";

export const FEATURE_CARD_CHROME =
	"bg-[var(--hkui-content2)] ring-1 ring-inset ring-[rgb(var(--color-ink-800-rgb)/0.07)] dark:ring-[rgba(245,222,165,0.12)] rounded-[var(--hkui-radius-xl)] shadow-[0_18px_40px_-26px_rgb(var(--color-ink-950-rgb)/0.5)]";

export const FEATURE_CARD_BG: CSSProperties = {
	backgroundImage:
		"radial-gradient(120% 84% at 0% 0%, rgb(var(--color-ink-600-rgb) / 0.14), transparent 56%)," +
		"radial-gradient(124% 92% at 100% 100%, rgba(241,205,112,0.18), transparent 60%)," +
		"linear-gradient(158deg, rgba(255,255,255,0.10), rgba(255,255,255,0) 42%)",
};

export const FEATURE_CARD_WELL =
	"relative w-full overflow-hidden rounded-[var(--hkui-radius-md)] bg-[rgb(var(--color-ink-800-rgb)/0.06)] ring-1 ring-inset ring-[rgb(var(--color-ink-950-rgb)/0.06)]";

import { STRIP_LOCALE_SCRIPT } from "../intl/paths";

export const INITIAL_LOADER_REACT_FALLBACK_MS = 5_500;

export const INITIAL_LOADER_WATCHDOG_MS = 6_000;
export const INITIAL_LOADER_TIMEOUT_CLASS = "hk-initial-loader-timeout";
export const INITIAL_LOADER_SKIP_CLASS = "hk-skip-initial-loader";

export const INITIAL_LOADER_WATCHDOG_SCRIPT = `!function(){var r=document.documentElement,strip=${STRIP_LOCALE_SCRIPT};if(window.location&&/^\\/(?:login|register)(?:\\/|$)/.test(strip(window.location.pathname))){r.classList.remove("initial-loader-active");r.classList.add(${JSON.stringify(
	INITIAL_LOADER_SKIP_CLASS,
)});return}window.setTimeout(function(){r.classList.add(${JSON.stringify(
	INITIAL_LOADER_TIMEOUT_CLASS,
)})},${INITIAL_LOADER_WATCHDOG_MS})}();`;

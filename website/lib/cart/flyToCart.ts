export const CART_FLY_TARGET_ATTR = "data-cart-fly-target";

export const CART_FLY_BADGE_ATTR = "data-cart-fly-badge";

const FLIGHT_MS = 900;

const LIFTOFF_OFFSET = 0.16;

const LANDING_LEAD_MS = 110;

function prefersReducedMotion(): boolean {
	return (
		typeof window !== "undefined" &&
		window.matchMedia("(prefers-reduced-motion: reduce)").matches
	);
}

function visibleRect(el: Element): DOMRect | null {
	const rect = el.getBoundingClientRect();
	if (rect.width <= 0 || rect.height <= 0) return null;
	return rect;
}

function findCartTargetRect(): DOMRect | null {
	const candidates = document.querySelectorAll(`[${CART_FLY_TARGET_ATTR}]`);
	for (const el of candidates) {
		const rect = visibleRect(el);
		if (rect) return rect;
	}
	return null;
}

export function bumpCartBadge(): void {
	const badge = document.querySelector(`[${CART_FLY_BADGE_ATTR}]`);
	if (!(badge instanceof HTMLElement)) return;
	if (prefersReducedMotion()) return;
	badge.animate(
		[
			{ transform: "scale(1)" },
			{ transform: "scale(1.38)", offset: 0.42 },
			{ transform: "scale(1)" },
		],
		{
			duration: 420,
			easing: "cubic-bezier(0.34, 1.56, 0.64, 1)",
		},
	);
}

export function flyToCart(origin: Element | null, quantity: number): void {
	if (typeof window === "undefined" || typeof document === "undefined") return;
	if (!origin || quantity < 1) return;

	if (prefersReducedMotion()) {
		bumpCartBadge();
		return;
	}

	const originRect = visibleRect(origin);
	const targetRect = findCartTargetRect();
	if (!originRect || !targetRect) {
		bumpCartBadge();
		return;
	}

	const from = {
		x: originRect.left + originRect.width / 2,
		y: originRect.top + originRect.height / 2,
	};
	const to = {
		x: targetRect.left + targetRect.width / 2,
		y: targetRect.top + targetRect.height / 2,
	};

	const dy = to.y - from.y;

	const carrier = document.createElement("div");
	carrier.style.cssText = [
		"position:fixed",
		"left:0",
		"top:0",
		`transform:translate3d(${from.x}px, ${from.y}px, 0)`,
		"pointer-events:none",
		"z-index:var(--z-toast, 90)",
		"will-change:transform",
	].join(";");
	carrier.setAttribute("aria-hidden", "true");

	const chip = document.createElement("div");
	chip.textContent = quantity > 99 ? "99+" : `+${quantity}`;
	chip.style.cssText = [
		"display:flex",
		"align-items:center",
		"justify-content:center",
		"min-width:26px",
		"height:26px",
		"padding:0 8px",
		"margin:-13px 0 0 -13px",
		"border-radius:999px",
		"background:var(--hkui-danger, #ea6021)",
		"color:var(--hkui-danger-foreground, #fff)",
		"font:700 13px/1 var(--hkui-font-sans, system-ui)",
		"letter-spacing:0.2px",
		"box-shadow:0 8px 20px -6px rgba(0,0,0,0.45)",
		"will-change:transform, opacity",
	].join(";");

	carrier.appendChild(chip);
	document.body.appendChild(carrier);

	const cleanup = () => {
		carrier.remove();
	};

	try {
		const horizontal = carrier.animate(
			[
				{ transform: `translate3d(${from.x}px, ${from.y}px, 0)` },
				{
					transform: `translate3d(${from.x}px, ${from.y}px, 0)`,
					offset: LIFTOFF_OFFSET,
					easing: "cubic-bezier(0.55, 0, 0.3, 1)",
				},
				{ transform: `translate3d(${to.x}px, ${from.y}px, 0)` },
			],
			{ duration: FLIGHT_MS },
		);

		chip.animate(
			[
				{
					transform: "translate3d(0, 0, 0) scale(0.55)",
					opacity: 0,
					easing: "cubic-bezier(0.34, 1.56, 0.64, 1)",
				},
				{
					transform: "translate3d(0, 0, 0) scale(1.12)",
					opacity: 1,
					offset: LIFTOFF_OFFSET,
					easing: "cubic-bezier(0.42, 0, 0.25, 1)",
				},
				{ transform: `translate3d(0, ${dy}px, 0) scale(0.42)`, opacity: 0 },
			],
			{ duration: FLIGHT_MS },
		);

		window.setTimeout(bumpCartBadge, FLIGHT_MS - LANDING_LEAD_MS);
		horizontal.finished.then(cleanup, cleanup);
	} catch {
		cleanup();
		bumpCartBadge();
	}
}

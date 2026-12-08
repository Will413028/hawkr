import { STRIP_LOCALE_SCRIPT } from "@/lib/intl/paths";

interface QuickViewOrigin {
	cx: number;
	cy: number;

	scrollY: number;

	openerUrl: string;
}

export const PRODUCT_QUICK_VIEW_PENDING_EVENT = "hk:product-quick-view-pending";
const PRODUCT_QUICK_VIEW_PENDING_MAX_MS = 15_000;

type ProductQuickViewPendingController = {
	show: () => void;
	hide: () => boolean;
	origin: QuickViewOrigin | null;
	originSetAt: number;
};

type ProductQuickViewWindow = Window & {
	__hkProductQuickViewPending?: ProductQuickViewPendingController;
};

export const PRODUCT_QUICK_VIEW_PENDING_BOOT_SCRIPT = `(()=>{var strip=${STRIP_LOCALE_SCRIPT},e=${JSON.stringify(
	PRODUCT_QUICK_VIEW_PENDING_EVENT,
)},a=null,l=0,c={show:function(){},hide:function(){return false},origin:a,originSetAt:l};self.__hkProductQuickViewPending=c;self.addEventListener(e,c.show);document.addEventListener("click",function(n){if(n.defaultPrevented||n.button!==0||n.altKey||n.ctrlKey||n.metaKey||n.shiftKey||!(n.target instanceof Element))return;var r=n.target.closest("a[href]");if(!r||r.hasAttribute("data-storefront-product-preview-trigger")||r.hasAttribute("download")||r.getAttribute("aria-disabled")==="true"||r.target&&r.target!=="_self")return;try{var o=new URL(r.href,location.href);if(o.origin===location.origin&&/^\\/products\\/[^/]+\\/?$/.test(strip(o.pathname))){var f=r.closest(".market-product-card"),d=r.querySelector("[data-zoom-card]")||(f&&f.querySelector("[data-zoom-card]"))||r,u=d.getBoundingClientRect();a={cx:u.left+u.width/2,cy:u.top+u.height/2,scrollY:self.scrollY,openerUrl:location.pathname+location.search};l=performance.now();c.origin=a;c.originSetAt=l}}catch{}},true)})();`;

export function announceProductQuickViewPending(): void {
	if (typeof window === "undefined") return;
	window.dispatchEvent(new Event(PRODUCT_QUICK_VIEW_PENDING_EVENT));
}

export function hideProductQuickViewPending(): boolean {
	if (typeof window === "undefined") return false;
	const pendingWindow = window as ProductQuickViewWindow;
	if (pendingWindow.__hkProductQuickViewPending) {
		return pendingWindow.__hkProductQuickViewPending.hide();
	}
	return false;
}

let origin: QuickViewOrigin | null = null;
let setAt = 0;

export function setQuickViewOrigin(next: QuickViewOrigin | null): void {
	origin = next;
	setAt = typeof performance !== "undefined" ? performance.now() : 0;
	if (typeof window !== "undefined") {
		const controller = (window as ProductQuickViewWindow)
			.__hkProductQuickViewPending;
		if (controller) {
			controller.origin = next;
			controller.originSetAt = setAt;
		}
	}
}

let quickViewOpenerUrl: string | null = null;

export function setQuickViewOpener(next: string | null): void {
	quickViewOpenerUrl = next;
}

export function isQuickViewOpener(href: string): boolean {
	if (!quickViewOpenerUrl || typeof window === "undefined") return false;
	try {
		const url = new URL(href, window.location.href);
		return `${url.pathname}${url.search}` === quickViewOpenerUrl;
	} catch {
		return false;
	}
}

export function readQuickViewOrigin(): QuickViewOrigin | null {
	const now = typeof performance !== "undefined" ? performance.now() : 0;
	if (
		origin &&
		(typeof performance === "undefined" ||
			now - setAt < PRODUCT_QUICK_VIEW_PENDING_MAX_MS)
	) {
		return origin;
	}
	if (typeof window === "undefined") return null;
	const controller = (window as ProductQuickViewWindow)
		.__hkProductQuickViewPending;
	if (
		controller?.origin &&
		now - controller.originSetAt < PRODUCT_QUICK_VIEW_PENDING_MAX_MS
	) {
		return controller.origin;
	}
	return null;
}

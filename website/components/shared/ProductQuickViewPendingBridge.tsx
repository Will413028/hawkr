import { PRODUCT_QUICK_VIEW_PENDING_BOOT_SCRIPT } from "@/lib/product/quickViewOrigin";

export default function ProductQuickViewPendingBridge() {
	return (
		<script
			// biome-ignore lint/security/noDangerouslySetInnerHtml: trusted pre-hydration interaction bridge
			dangerouslySetInnerHTML={{
				__html: PRODUCT_QUICK_VIEW_PENDING_BOOT_SCRIPT,
			}}
		/>
	);
}

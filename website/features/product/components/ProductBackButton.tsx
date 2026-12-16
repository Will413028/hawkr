"use client";

import {
	COMPACT_BACK_CONTROL_CLASSNAME,
	CompactBackIcon,
} from "@/components/shared/CompactBackControl";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

export default function ProductBackButton() {
	const router = useObservedRouter("product_back_button");

	const handleBack = () => {
		if (typeof window !== "undefined" && window.history.length > 1) {
			router.back();
		} else {
			router.push("/market/products");
		}
	};

	return (
		<button
			type="button"
			onClick={handleBack}
			data-zoom-back=""
			aria-label="返回"
			className={COMPACT_BACK_CONTROL_CLASSNAME}
		>
			<CompactBackIcon />
			返回
		</button>
	);
}

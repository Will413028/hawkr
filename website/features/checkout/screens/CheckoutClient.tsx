"use client";

import { useSearchParams } from "next/navigation";
import * as React from "react";
import { useZoneIdentity } from "@/lib/auth/zone-identity";
import CartCheckout from "./CartCheckout";
import QuoteCheckout from "./QuoteCheckout";

export default function CheckoutClient() {
	return (
		<React.Suspense fallback={null}>
			<Inner />
		</React.Suspense>
	);
}

function Inner() {
	useZoneIdentity();
	const params = useSearchParams();
	const [quote] = React.useState(() => {
		const requestId = params?.get("request_id") ?? "";
		const sellerResponseId = params?.get("seller_response_id") ?? "";
		const version = params?.get("version") ?? "";
		const conversationId = params?.get("conversation_id") || null;
		return requestId && sellerResponseId && version
			? { requestId, sellerResponseId, version, conversationId }
			: null;
	});
	return quote ? <QuoteCheckout {...quote} /> : <CartCheckout />;
}

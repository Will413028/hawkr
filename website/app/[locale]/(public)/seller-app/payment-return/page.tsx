import type { Metadata } from "next";
import { Suspense } from "react";
import { ReturnHeading } from "@/features/seller-app/PaymentReturnHeading";
import { localeFromParam, noindexMetadata } from "@/lib/seo/metadata";

export const metadata: Metadata = noindexMetadata();

const COPY = {
	"zh-TW": {
		done: "收款帳戶設定完成",
		expired: "連結已過期",
		action: "請回到 hawkr 賣家 App",
	},
	en: {
		done: "Payment account setup is complete",
		expired: "This link has expired",
		action: "Please return to the hawkr Seller app",
	},
} as const;

export default async function SellerAppPaymentReturnPage({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const copy = COPY[localeFromParam(locale)];
	return (
		<div className="mx-auto flex min-h-[60vh] max-w-md flex-col items-center justify-center gap-3 px-4 text-center">
			<Suspense fallback={<h1 className="text-xl font-bold">{copy.done}</h1>}>
				<ReturnHeading done={copy.done} expired={copy.expired} />
			</Suspense>
			<p>{copy.action}</p>
		</div>
	);
}

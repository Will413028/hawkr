import { notFound } from "next/navigation";
import { Suspense } from "react";
import { HAWKR_AGENT_ENABLED } from "@/features/procurement-assistant/availability";
import BuyerOfferDemo from "@/features/procurement-rfq-demo/BuyerOfferDemo";

export const metadata = {
	title: { absolute: "Hawkr Agent｜買家出價商務線 demo" },
	robots: { index: false, follow: false },
};

export default function Page({
	searchParams,
}: {
	searchParams: Promise<{ request_id?: string }>;
}) {
	if (!HAWKR_AGENT_ENABLED) notFound();

	return (
		<Suspense fallback={null}>
			<RfqDemoContent searchParams={searchParams} />
		</Suspense>
	);
}

async function RfqDemoContent({
	searchParams,
}: {
	searchParams: Promise<{ request_id?: string }>;
}) {
	const { request_id: requestId } = await searchParams;
	if (!requestId) {
		return (
			<div style={{ maxWidth: 640, margin: "0 auto", padding: "48px 24px" }}>
				<h1>缺少 request_id</h1>
				<p>
					網址加上 <code>?request_id=&lt;你的採購需求 id&gt;</code> 再開一次。
				</p>
			</div>
		);
	}

	return <BuyerOfferDemo requestId={requestId} />;
}

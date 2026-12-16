import PaymentLandingClient from "@/features/payments/screens/PaymentLandingClient";

export const metadata = { title: "付款處理中" };

interface PageProps {
	params: Promise<{ orderNo: string }>;
}

export function generateStaticParams() {
	return [{ orderNo: "0" }];
}

export default async function Page({ params }: PageProps) {
	const { orderNo } = await params;
	return <PaymentLandingClient orderNo={orderNo} />;
}

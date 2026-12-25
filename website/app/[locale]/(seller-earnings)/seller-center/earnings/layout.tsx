import "@/styles/features/seller-center.css";
import EarningsZone from "@/features/seller-center/earnings/EarningsZone";
import { noindexMetadata } from "@/lib/seo/metadata";

export const metadata = noindexMetadata();

export default function EarningsLayout({
	children,
}: {
	children: React.ReactNode;
}) {
	return <EarningsZone>{children}</EarningsZone>;
}

import "@/styles/features/seller-center.css";
import "@/styles/features/delegated-operations.css";
import { noindexMetadata } from "@/lib/seo/metadata";

export const metadata = noindexMetadata();

export default function DelegatedWorkspaceLayout({
	children,
}: {
	children: React.ReactNode;
}) {
	return <>{children}</>;
}

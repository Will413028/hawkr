import { notFound } from "next/navigation";
import { Suspense } from "react";
import DelegatedRuntimeBoundary from "@/features/delegated-operations/components/DelegatedRuntimeBoundary";
import { getEnv } from "@/lib/config/env";

export default async function DelegatedStoreLayout({
	children,
	params,
}: {
	children: React.ReactNode;
	params: Promise<{ storeId: string }>;
}) {
	const { storeId } = await params;
	if (!/^\d{1,19}$/.test(storeId)) notFound();
	return (
		<Suspense fallback={null}>
			<DelegatedRuntimeBoundary admOrigin={getEnv().admOrigin}>
				{children}
			</DelegatedRuntimeBoundary>
		</Suspense>
	);
}

export function generateStaticParams() {
	return [{ storeId: "1" }];
}

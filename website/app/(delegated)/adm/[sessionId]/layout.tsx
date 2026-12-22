import { notFound } from "next/navigation";
import { Suspense } from "react";
import DelegatedRuntimeBoundary from "@/features/delegated-operations/components/DelegatedRuntimeBoundary";
import { isDelegatedSessionId } from "@/lib/api/delegated-session-id";
import { getEnv } from "@/lib/config/env";

export default async function DelegatedSessionLayout({
	children,
	params,
}: {
	children: React.ReactNode;
	params: Promise<{ sessionId: string }>;
}) {
	const { sessionId } = await params;
	if (!isDelegatedSessionId(sessionId)) notFound();
	return (
		<Suspense fallback={null}>
			<DelegatedRuntimeBoundary admOrigin={getEnv().admOrigin}>
				{children}
			</DelegatedRuntimeBoundary>
		</Suspense>
	);
}

export function generateStaticParams() {
	return [{ sessionId: "1" }];
}

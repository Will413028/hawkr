import AssistantWorkspace from "@/features/procurement-assistant/AssistantWorkspace";
import { HAWKR_AGENT_ENABLED } from "@/features/procurement-assistant/availability";
import { readAgentCapabilities } from "@/features/procurement-assistant/capabilities.server";
import { redirect } from "@/lib/intl/navigation";
import { localeFromParam } from "@/lib/seo/metadata";

export const metadata = { title: { absolute: "Hawkr Agent｜採購經理" } };

export default async function Page({
	params,
	searchParams,
}: {
	params: Promise<{ locale: string }>;
	searchParams: Promise<{ requestId?: string }>;
}) {
	if (!HAWKR_AGENT_ENABLED) {
		redirect({
			href: "/account/messages",
			locale: localeFromParam((await params).locale),
		});
	}

	const { requestId } = await searchParams;
	return (
		<AssistantWorkspace
			initialRequestId={requestId ?? null}
			capabilities={readAgentCapabilities()}
		/>
	);
}

"use client";

import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import HawkrAgentMark from "@/features/procurement-assistant/HawkrAgentMark";
import { ASSISTANT_PROCUREMENT_PATH } from "@/features/procurement-assistant/routes";

export default function AssistantConversationNotFound() {
	const te = useTranslations("errors.shell");
	return (
		<section
			className="thread-page assistant-route-state"
			aria-labelledby="assistant-not-found-title"
		>
			<HawkrAgentMark className="assistant-route-state__mark" hideBadge />
			<h1 id="assistant-not-found-title">{te("assistantNotFoundTitle")}</h1>
			<p>{te("assistantNotFoundDescription")}</p>
			<div className="assistant-route-state__actions">
				<Link href={ASSISTANT_PROCUREMENT_PATH}>{te("assistantStartNew")}</Link>
				<Link href="/account/messages">{te("assistantBackToMessages")}</Link>
			</div>
		</section>
	);
}

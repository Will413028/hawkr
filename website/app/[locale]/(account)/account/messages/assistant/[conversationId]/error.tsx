"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { Button } from "@/components/ui";

export default function AssistantConversationError({
	reset,
}: {
	error: Error & { digest?: string };
	reset: () => void;
}) {
	const te = useTranslations("errors.shell");
	return (
		<section
			className="thread-page assistant-route-state"
			aria-labelledby="assistant-error-title"
		>
			<span className="assistant-route-state__mark" aria-hidden="true">
				<AppIcon name="warning" size={26} />
			</span>
			<h1 id="assistant-error-title">{te("assistantLoadTitle")}</h1>
			<p>{te("assistantLoadDescription")}</p>
			<div className="assistant-route-state__actions">
				<Button onClick={reset}>{te("assistantReload")}</Button>
				<Link href="/account/messages">{te("assistantBackToMessages")}</Link>
			</div>
		</section>
	);
}

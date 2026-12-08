import { isVercelDeploymentHost } from "@/lib/seo/canonical-host";
import { type SentryLikeEvent, scrubSentryEvent } from "./scrub";
import {
	type SentryHint,
	type TaggableEvent,
	tagBackendTrace,
} from "./trace-tag";

export function isPreviewDeploymentHost(
	hostname: string | null | undefined,
): boolean {
	if (typeof hostname !== "string") return false;
	return isVercelDeploymentHost(hostname.toLowerCase());
}

export function clientBeforeSend<T extends SentryLikeEvent & TaggableEvent>(
	event: T,
	hint?: SentryHint,
	hostname: string | null | undefined = globalThis.location?.hostname,
): T | null {
	if (isPreviewDeploymentHost(hostname)) return null;
	return scrubSentryEvent(tagBackendTrace(event, hint));
}

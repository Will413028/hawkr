import { createClient } from "@connectrpc/connect";
import { ModerationAppService } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { authedTransport } from "@/lib/connect/transport";

export function listMyEnforcements(pageToken: string) {
	return createClient(
		ModerationAppService,
		authedTransport(),
	).listMyEnforcements({ pageToken });
}

export function getMyEnforcement(enforcementId: string) {
	return createClient(ModerationAppService, authedTransport()).getMyEnforcement(
		{ enforcementId },
	);
}

export function submitEnforcementAppeal(input: {
	enforcementId: string;
	reason: string;
	requestId: string;
}) {
	return createClient(
		ModerationAppService,
		authedTransport(),
	).submitEnforcementAppeal(input);
}

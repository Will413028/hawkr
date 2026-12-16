"use client";

import ErrorState from "@/components/shared/ErrorState";
import type { RequiredAccess } from "@/lib/auth/redirect";

export default function ZoneUnavailable({
	required,
}: {
	required: RequiredAccess;
}) {
	return (
		<ErrorState
			error={new Error(`session unavailable: ${required}`)}
			reset={() => window.location.reload()}
		/>
	);
}

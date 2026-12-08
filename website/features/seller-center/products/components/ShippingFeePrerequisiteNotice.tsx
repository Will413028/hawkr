"use client";

import type { GetMyOnboardingResponse } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import Link from "@/components/shared/Link";
import WarningNotice from "@/components/shared/WarningNotice";
import { onboardingTaskNext } from "@/features/seller-center/dashboard/onboardingTasks";
import { useUiText } from "@/lib/i18n/ui-text";
import { shippingFeePrerequisite } from "../shippingFeePrerequisite";

export default function ShippingFeePrerequisiteNotice({
	onboarding,
}: {
	onboarding: GetMyOnboardingResponse | null;
}) {
	const ut = useUiText();
	const task = shippingFeePrerequisite(onboarding);
	if (task === undefined) return null;
	const next = onboardingTaskNext(ut, task.action);
	return (
		<WarningNotice>
			<span>{task.status?.message ?? task.title?.message}</span>
			{next && (
				<Link href={next.href} className="underline">
					{next.label}
				</Link>
			)}
		</WarningNotice>
	);
}

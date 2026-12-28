"use client";

import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import Link from "@/components/shared/Link";
import WarningNotice from "@/components/shared/WarningNotice";
import { useSellerMeasures } from "@/lib/hooks/useSellerMeasures";
import { useUiText } from "@/lib/i18n/ui-text";
import { measureHref, terminationNoticeText } from "./measureDisplay";

export default function TerminationNoticeBanner() {
	const ut = useUiText();
	const { records } = useSellerMeasures(MeasureState.SCHEDULED);
	const notices = records.flatMap((measure) => {
		const text = terminationNoticeText(ut, measure);
		return text ? [{ measure, text }] : [];
	});
	if (notices.length === 0) return null;
	return (
		<>
			{notices.map(({ measure, text }) => (
				<WarningNotice key={measure.id}>
					<span>{text}</span>
					<Link href={measureHref(measure)} className="font-bold underline">
						措施與申覆
					</Link>
				</WarningNotice>
			))}
		</>
	);
}

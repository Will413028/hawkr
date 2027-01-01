import type { CaseReport } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import {
	BuyerReference,
	StoreReference,
} from "@/components/reference/Reference";
import { reporterKindText, reporterParty } from "./moderation-text";

export function ReporterName({
	report,
}: {
	report: Pick<CaseReport, "reporter">;
}) {
	const party = reporterParty(report);
	return (
		<>
			{reporterKindText(report)}
			{party?.kind === "buyer" && <BuyerReference id={party.id} />}
			{party?.kind === "store" && <StoreReference id={party.id} />}
		</>
	);
}

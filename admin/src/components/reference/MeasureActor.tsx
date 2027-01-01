import type { MeasureActor } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { measureSystemActorText } from "@/lib/measure-actor";
import { AdminReference } from "./Reference";

export function MeasureActorName({
	actor,
	context = "measure",
}: {
	actor: MeasureActor | undefined;
	context?: "measure" | "revision" | "table";
}) {
	if (actor?.actor.case === "adminId" && actor.actor.value)
		return (
			<>
				{context === "measure" && "操作者："}
				<AdminReference id={actor.actor.value} />
			</>
		);
	return measureSystemActorText(actor, context);
}

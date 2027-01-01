import { AdminReference } from "./Reference";

export function ActorTime({
	adminId,
	time,
}: {
	adminId: string;
	time: string;
}) {
	if (!adminId && time === "-") return "-";
	return (
		<>
			<AdminReference id={adminId} />・{time}
		</>
	);
}

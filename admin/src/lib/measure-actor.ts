export function measureActorText(
	actor: MeasureActor | undefined,
	context: "measure" | "revision" | "table" = "measure",
): string {
	if (!actor) return "-";
	switch (actor.actor.case) {
		case "adminId":
			return actor.actor.value
				? context === "measure"
					? `操作者 ID：${actor.actor.value}`
					: actor.actor.value
				: "-";
		case "systemCause":
			switch (actor.actor.value) {
				case MeasureSystemCause.CONTENT_MATCH:
					if (context === "revision") return "內容比對命中，自動下架";
					return context === "table"
						? "系統（內容比對）"
						: "操作者：系統（內容比對）";
				case MeasureSystemCause.STORE_CLOSED:
					return "店家關閉，預告終止隨之結束";
				case MeasureSystemCause.ACCOUNT_DELETED:
					return "帳號已刪除，處分隨之結束";
				case MeasureSystemCause.MEASURE_ENDED:
					return context === "measure" ? "操作者：系統" : "系統";
				default:
					return "-";
			}
		default:
			return "-";
	}
}

import {
	type MeasureActor,
	MeasureSystemCause,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";

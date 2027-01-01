import type { AuditLog } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { AuditResourceType } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { StoreReference } from "@/components/reference/Reference";
import { delegatedAuditResourceDisplay } from "../labels";

export function AuditResourceName({
	entry,
}: {
	entry: Pick<AuditLog, "resourceType" | "resourceName" | "resourceId">;
}) {
	if (entry.resourceType === AuditResourceType.STOREFRONT && entry.resourceId)
		return (
			<StoreReference
				id={entry.resourceId}
				name={entry.resourceName}
				href={null}
			/>
		);
	return delegatedAuditResourceDisplay(entry);
}

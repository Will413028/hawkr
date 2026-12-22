import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	AuditLogSchema,
	AuditOrigin,
	AuthorizationSchema,
	AuthorizationSource,
	CapabilityDescriptorSchema,
	SessionSchema,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
	DelegationStatus,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";

export const at = (minute: number) =>
	timestampFromDate(new Date(Date.UTC(2026, 11, 1, 6, minute)));

export function session(init: MessageInitShape<typeof SessionSchema> = {}) {
	return create(SessionSchema, {
		id: "0196a2b0-0000-7000-8000-000000000001",
		displayCode: "OPS-1KXP05J5SRQPS",
		target: {
			storeId: "2685914682",
			sellerAccountId: "2685914682",
			storeName: "梨山盛花園",
		},
		actor: { adminId: "2661027599", displayName: "alexischen" },
		reason: DelegationReason.SELLER_REQUEST,
		caseReference: "HK-2026-0814",
		capabilities: [Capability.STOREFRONT_READ, Capability.STOREFRONT_WRITE],
		issueTime: at(0),
		expireTime: at(10),
		status: DelegationStatus.ACTIVE,
		revision: 1,
		...(init as object),
	} as MessageInitShape<typeof SessionSchema>);
}

export function auditLog(init: MessageInitShape<typeof AuditLogSchema> = {}) {
	return create(AuditLogSchema, {
		id: "7494008268352651264",
		sessionId: "0196a2b0-0000-7000-8000-000000000001",
		createTime: at(1),
		confirmTime: at(1),
		actor: { adminId: "2661027599", displayName: "alexischen" },
		target: {
			storeId: "2685914682",
			sellerAccountId: "2685914682",
			storeName: "梨山盛花園",
		},
		action: AuditAction.STOREFRONT_UPDATE,
		riskLevel: RiskLevel.MEDIUM,
		capability: Capability.STOREFRONT_WRITE,
		resourceType: AuditResourceType.STOREFRONT,
		resourceId: "2685914682",
		resourceName: "梨山盛花園",
		reason: DelegationReason.SELLER_REQUEST,
		caseReference: "HK-2026-0814",
		result: AuditResult.SUCCEEDED,
		origin: AuditOrigin.INTERACTIVE,
		...(init as object),
	} as MessageInitShape<typeof AuditLogSchema>);
}

export function authorization(
	init: MessageInitShape<typeof AuthorizationSchema> = {},
) {
	return create(AuthorizationSchema, {
		id: "91",
		storeId: "2685914682",
		source: AuthorizationSource.CONTRACT,
		sourceReference: "CT-2026-0188",
		capabilities: [Capability.PRODUCTS_READ, Capability.PRODUCTS_WRITE],
		effectiveFrom: at(0),
		approvedByAdminId: "2661027599",
		approvedByDisplayName: "alexischen",
		approveTime: at(0),
		effective: true,
		createTime: at(0),
		updateTime: at(0),
		...(init as object),
	} as MessageInitShape<typeof AuthorizationSchema>);
}

export const CATALOG = [
	create(CapabilityDescriptorSchema, {
		capability: Capability.PRODUCTS_READ,
		riskLevel: RiskLevel.LOW,
	}),
	create(CapabilityDescriptorSchema, {
		capability: Capability.PRODUCTS_WRITE,
		riskLevel: RiskLevel.MEDIUM,
		dependsOn: [Capability.PRODUCTS_READ],
	}),
	create(CapabilityDescriptorSchema, {
		capability: Capability.PRODUCTS_DELETE,
		riskLevel: RiskLevel.HIGH,
	}),
];

export const UUID_V4 =
	/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/u;

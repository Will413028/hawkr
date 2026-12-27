import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { RoleSlot } from "./active-role";

export { getStoredActiveRole as getActiveRole } from "./active-role";
export type { RoleSlot };

export interface IdentityEnforcement {
	category: PolicyCategory;

	reason: string;
}

export interface Identity {
	accountId: string;

	isSeller: boolean;
	nickname?: string;
	avatarKey?: string;
	suspension?: IdentityEnforcement;
	restriction?: IdentityEnforcement;
}

export type DelegatedOperationState =
	| "active"
	| "expiring"
	| "expired"
	| "revoked"
	| "end_unknown"
	| "target_mismatch"
	| "invalid";

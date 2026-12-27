import { Code, ConnectError } from "@connectrpc/connect";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import {
	type Store,
	type StoreOpeningUnavailability,
	StoreOpeningUnavailableReason,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { ApplyStoreInput, StoreUpdate } from "./repo";

export type StoreOpeningRefusal =
	| "terminated"
	| "suspended"
	| "accountDeleting"
	| "buyerRestricted"
	| "storeExists";

export interface StoreOpeningNotice {
	refusal: StoreOpeningRefusal | null;
	message: string | undefined;
}

export function storeOpeningRefusalHasAppealLink(
	refusal: StoreOpeningRefusal | null,
): boolean {
	return refusal === "terminated" || refusal === "suspended";
}

function refusalOf(
	reason: StoreOpeningUnavailableReason,
): StoreOpeningRefusal | null {
	switch (reason) {
		case StoreOpeningUnavailableReason.TERMINATED:
			return "terminated";
		case StoreOpeningUnavailableReason.SUSPENDED:
			return "suspended";
		case StoreOpeningUnavailableReason.ACCOUNT_DELETING:
			return "accountDeleting";
		case StoreOpeningUnavailableReason.BUYER_RESTRICTED:
			return "buyerRestricted";
		case StoreOpeningUnavailableReason.STORE_EXISTS:
			return "storeExists";
		default:
			return null;
	}
}

export function storeOpeningGate(answer: {
	canApplyStore: boolean;
	unavailabilities: readonly StoreOpeningUnavailability[];
}): { blocked: boolean } & StoreOpeningNotice {
	if (answer.canApplyStore) {
		return { blocked: false, refusal: null, message: undefined };
	}
	const first = answer.unavailabilities[0];
	return {
		blocked: true,
		refusal: first ? refusalOf(first.reason) : null,
		message: first?.message?.message || undefined,
	};
}

export function storeOpeningRefusal(error: unknown): StoreOpeningNotice | null {
	const e = ConnectError.from(error);
	if (e.code !== Code.FailedPrecondition && e.code !== Code.PermissionDenied) {
		return null;
	}
	const facts = factsFromError(e);
	const d = classifyError(facts);
	if (d.action !== "reason") return null;
	const refusal = (() => {
		if (d.reason === ErrorReason.STORE_OPENING_TERMINATED) return "terminated";
		if (d.reason === ErrorReason.STORE_OPENING_SUSPENDED) return "suspended";
		if (d.reason === ErrorReason.BUYER_RESTRICTED) return "buyerRestricted";
		return null;
	})();
	if (refusal === null) return null;
	return { refusal, message: facts.localizedMessage || undefined };
}

export interface PersistSellerOnboardingDeps {
	applyStore: (input: ApplyStoreInput) => Promise<Store>;

	fetchStore: () => Promise<{ store?: Store }>;
	updateStore: (update: StoreUpdate) => Promise<{ store?: Store }>;
}

export type SellerOnboardingPersistenceResult = "created" | "updated";

export interface FinalizeSellerOnboardingDeps
	extends PersistSellerOnboardingDeps {
	complete: (etag: string) => Promise<unknown>;
	onCompleted: (result: SellerOnboardingPersistenceResult) => void;
}

function isCode(error: unknown, code: Code): boolean {
	return error != null && ConnectError.from(error).code === code;
}

async function fetchExistingStore(
	fetchStore: PersistSellerOnboardingDeps["fetchStore"],
): Promise<Store | null> {
	try {
		return (await fetchStore()).store ?? null;
	} catch (e) {
		if (isCode(e, Code.NotFound)) return null;
		throw e;
	}
}

function onboardingUpdate(
	existing: Store,
	input: ApplyStoreInput,
): StoreUpdate {
	return {
		etag: existing.etag,
		storeName: input.storeName,
		...(input.description === undefined
			? {}
			: { description: input.description }),
		...(input.contactPhone === undefined
			? {}
			: { contactPhone: input.contactPhone }),
		...(input.address === undefined ? {} : { address: input.address }),
	};
}

async function updateExisting(
	existing: Store,
	input: ApplyStoreInput,
	deps: PersistSellerOnboardingDeps,
): Promise<Store> {
	const res = await deps.updateStore(onboardingUpdate(existing, input));
	return res.store ?? existing;
}

export async function persistSellerOnboarding(
	input: ApplyStoreInput,
	deps: PersistSellerOnboardingDeps,
): Promise<{ result: SellerOnboardingPersistenceResult; store: Store }> {
	const existing = await fetchExistingStore(deps.fetchStore);
	if (existing) {
		return {
			result: "updated",
			store: await updateExisting(existing, input, deps),
		};
	}
	return { result: "created", store: await deps.applyStore(input) };
}

export async function finalizeSellerOnboarding(
	input: ApplyStoreInput,
	deps: FinalizeSellerOnboardingDeps,
): Promise<SellerOnboardingPersistenceResult> {
	const { result, store } = await persistSellerOnboarding(input, deps);
	await deps.complete(store.etag);
	try {
		deps.onCompleted(result);
	} catch {}
	return result;
}

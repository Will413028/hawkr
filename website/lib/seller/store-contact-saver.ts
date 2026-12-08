import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import { type SubmitError, submitError } from "@hawkr/api/connect/submit";
import type { Store } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { countyCodeOfTownCode } from "@hawkr/twaddr/lookup";
import type { StorefrontWriteResult, StoreUpdate } from "./repo";
import type { StoreContact } from "./store-contact";
import { type StoreChanges, storeChangesFromKyc } from "./store-form";

export interface StoreFormDraft {
	contact: StoreContact;
	address: { countyCode: string; townCode: string; detail: string };
}

export function storeDraftOf(store: Store | undefined): StoreFormDraft {
	const townCode = store?.address?.townCode ?? "";
	return {
		contact: {
			contactName: store?.contactName ?? "",
			contactMobile: store?.contactMobile ?? "",
			supportEmail: store?.supportEmail ?? "",
		},
		address: {
			countyCode: countyCodeOfTownCode(townCode),
			townCode,
			detail: (store?.address?.addressDetail ?? "").trim(),
		},
	};
}

export type StoreSaveResult =
	| { kind: "idle" }
	| { kind: "saved"; store: Store }
	| { kind: "conflict" }
	| { kind: "failed"; failure: Exclude<SubmitError, { kind: "conflict" }> };

export interface StoreContactSaverDeps {
	save(update: StoreUpdate): Promise<StorefrontWriteResult>;

	defaults: DefaultErrorText;
}

export interface StoreContactSaver {
	adopt(store: Store | undefined): void;

	rebase(draft: StoreFormDraft, latest: Store | undefined): StoreFormDraft;

	pending(draft: StoreFormDraft): StoreChanges | null;

	flush(draft: StoreFormDraft): Promise<StoreSaveResult>;
}

export function createStoreContactSaver(
	deps: StoreContactSaverDeps,
): StoreContactSaver {
	let baseline: Store | undefined;
	let etag = "";
	let chain: Promise<unknown> = Promise.resolve();

	const adopt = (store: Store | undefined) => {
		baseline = store;
		etag = store?.etag ?? "";
	};

	const rebase = (
		draft: StoreFormDraft,
		latest: Store | undefined,
	): StoreFormDraft => {
		const was = storeDraftOf(baseline);
		const server = storeDraftOf(latest);
		const same = (a: string, b: string) => a.trim() === b.trim();
		const pick = (mine: string, base: string, theirs: string) =>
			same(mine, base) ? theirs : mine;
		const addressEdited =
			draft.address.countyCode !== was.address.countyCode ||
			!same(draft.address.townCode, was.address.townCode) ||
			!same(draft.address.detail, was.address.detail);
		adopt(latest);
		return {
			contact: {
				contactName: pick(
					draft.contact.contactName,
					was.contact.contactName,
					server.contact.contactName,
				),
				contactMobile: pick(
					draft.contact.contactMobile,
					was.contact.contactMobile,
					server.contact.contactMobile,
				),
				supportEmail: pick(
					draft.contact.supportEmail,
					was.contact.supportEmail,
					server.contact.supportEmail,
				),
			},
			address: addressEdited ? draft.address : server.address,
		};
	};

	const pending = (draft: StoreFormDraft): StoreChanges | null => {
		if (!baseline || !etag) return null;
		const changes = storeChangesFromKyc(baseline, draft);
		return Object.keys(changes).length > 0 ? changes : null;
	};

	const run = async (draft: StoreFormDraft): Promise<StoreSaveResult> => {
		const changes = pending(draft);
		if (!changes) return { kind: "idle" };
		try {
			const written = await deps.save({ etag, ...changes });
			if (written.store) adopt(written.store);
			return written.store
				? { kind: "saved", store: written.store }
				: { kind: "idle" };
		} catch (e) {
			const failure = submitError(
				e,
				deps.defaults,
				SellerAppService.method.updateMyStore,
			);
			if (failure.kind === "conflict") return { kind: "conflict" };
			return { kind: "failed", failure };
		}
	};

	const flush = (draft: StoreFormDraft): Promise<StoreSaveResult> => {
		const next = chain.then(
			() => run(draft),
			() => run(draft),
		);
		chain = next;
		return next;
	};

	return { adopt, rebase, pending, flush };
}

"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorText } from "@hawkr/api/connect/errors";
import {
	submitError as classifySubmitError,
	type SubmitError,
} from "@hawkr/api/connect/submit";
import { IdentityAppService } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import {
	AgreementKind,
	KYCField,
	KYCStatus,
	SellerAppService,
	type StoreField,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerKYCStatus } from "@hawkr/ui-text/keys";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { AddressFields } from "@/components/shared/address/AddressFields";
import { BackLink } from "@/components/shared/BackLink";
import BrandLogo from "@/components/shared/BrandLogo";
import BrandLogoLoader from "@/components/shared/BrandLogoLoader";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { DatePicker } from "@/components/ui/DatePicker";
import { ImageUploader } from "@/components/ui/ImageUploader";
import { Input } from "@/components/ui/Input";
import { AgreementCheckbox } from "@/features/seller/components/AgreementCheckbox";
import { useAuth } from "@/lib/auth/context";
import { actionErrorText } from "@/lib/connect/error-text";
import { CodedError, errorRef } from "@/lib/errors/coded";
import { useContactEmail } from "@/lib/hooks/useContactEmail";
import { useResettableError } from "@/lib/hooks/useResettableError";
import {
	useInvalidateSellerSelf,
	useMyKyc,
	useMyOnboarding,
	useSellerSelf,
	useSetMyKyc,
} from "@/lib/hooks/useSellerSelf";
import { useVersionConflict } from "@/lib/hooks/useVersionConflict";
import {
	optionalText,
	useDefaultErrorText,
	useErrorRefText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { uploadSecureDocument } from "@/lib/media/secure-upload";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import {
	AGREEMENT_OUTDATED_NOTICE,
	acceptancesOf,
	agreementUrl,
	isAgreementOutdated,
} from "@/lib/seller/agreements";
import {
	type AccountContactEmail,
	isContactEmailRequired,
	setContactEmail,
	validateContactEmail,
} from "@/lib/seller/contact-email";
import { EARNINGS_PATH } from "@/lib/seller/earnings-path";
import {
	adoptExistingApplication,
	adoptSavedDocs,
	type BusinessLookup,
	baselineAfterSave,
	buildSaveKycDraftRequest,
	type CertificationSectionId,
	cancelKyc,
	EMPTY_KYC_DOCS,
	EMPTY_KYC_FORM,
	fetchMyKyc,
	type KycDoc,
	type KycDocs,
	type KycForm,
	type KycIssueMessages,
	kycDocsOf,
	kycDocumentNotice,
	kycDraftDiscardable,
	kycEditable,
	kycFieldLabel,
	kycFieldOfPath,
	kycFormKeyOfDraftPath,
	kycFormOf,
	kycIssueMessages,
	kycTypeOf,
	lookupBusinessRegistration,
	mergeLatestDocs,
	mergeLatestForm,
	missingItemsOf,
	resumeSectionOf,
	SECTION_LABELS,
	type SellerType,
	saveKycDraft,
	submitKyc,
} from "@/lib/seller/kyc";
import {
	paymentAccountTask,
	platformReviewCompleted,
} from "@/lib/seller/onboarding-summary";
import { fetchMyStore, updateMyStore } from "@/lib/seller/repo";
import { SELLER_COUNTRY_REGION_CODE } from "@/lib/seller/seller-region";
import { isStoreCertified, type MyStore } from "@/lib/seller/store";
import {
	EMPTY_STORE_CONTACT,
	hasStoreContactErrors,
	type StoreContact,
	type StoreContactErrors,
	storeContactErrors,
	storeContactErrorText,
	storeContactServerErrors,
	storeMissingItemsOf,
	submitPreconditionMessage,
} from "@/lib/seller/store-contact";
import {
	createStoreContactSaver,
	type StoreFormDraft,
	storeDraftOf,
} from "@/lib/seller/store-contact-saver";
import { storeAddressInputError } from "@/lib/seller/store-form";
import { PaymentAccountSection } from "./PaymentAccountSection";
import { PlatformReviewSection } from "./PlatformReviewSection";

interface StoreAddressState {
	countyCode: string;
	locality: string;
	detail: string;
}

type ErrorOf = (key: keyof KycForm) => string | null;

interface SectionAnchor {
	id: CertificationSectionId;
	label: string;
	requiredFor: SellerType | "both";
}

type DiscardDraftInitiator = "type-switch" | "action-bar" | "withdraw";

const SECTIONS: SectionAnchor[] = [
	{ id: "company", label: "1. 公司資訊", requiredFor: "business" },
	{ id: "other", label: "2. 商家營運資訊", requiredFor: "both" },
	{ id: "documents", label: "3. 補充文件", requiredFor: "business" },
	{ id: "confirm", label: "4. 確認送出", requiredFor: "both" },
];

function visibleSections(t: SellerType) {
	return SECTIONS.filter(
		(s) => s.requiredFor === "both" || s.requiredFor === t,
	).map((s, i) => ({
		...s,
		label: `${i + 1}. ${s.label.replace(/^\d+\.\s/, "")}`,
	}));
}

function storeDefaults(me: MyStore | null): {
	form: Partial<KycForm>;
	address: StoreAddressState;
	contact: StoreContact;
} {
	const store = me?.store;
	const draft = storeDraftOf(store);
	return {
		form: {
			companyPhone: (store?.contactPhone ?? "").trim(),
		},
		address: draft.address,
		contact: draft.contact,
	};
}

function withStoreDefaults(form: KycForm, defaults: Partial<KycForm>): KycForm {
	return {
		...form,
		companyPhone: defaults.companyPhone ?? form.companyPhone,
	};
}

interface ServerFieldError {
	key: keyof KycForm;
	value: string;
	message: string;
}

const CONTACT_EMAIL_LABEL = "金流商聯絡信箱";
const CONTACT_EMAIL_HINT = "金流商會用這個信箱聯絡你收款事宜";

const KYC_AGREEMENT_KINDS = [AgreementKind.KYC_PRIVACY_NOTICE] as const;

export default function CertificationsClient() {
	const tCertification = useTranslations("sellerCenter.certification");
	const tEarnings = useTranslations("sellerCenter.earnings");
	const defaults = useDefaultErrorText();
	const ut = useUiText();
	const refText = useErrorRefText();
	const versionConflictText = refText(
		errorRef("common.versionConflictApplication"),
	);
	const searchParams = useSearchParams();
	const invalidateSelf = useInvalidateSellerSelf();
	const setMyKyc = useSetMyKyc();
	const { status: authStatus } = useAuth();
	const { data: seller, loading: sellerLoading } = useSellerSelf();
	const { application, loading: kycLoading, error: kycLoadError } = useMyKyc();
	const {
		onboarding,
		loading: onboardingLoading,
		error: onboardingError,
		refetch: refetchOnboarding,
	} = useMyOnboarding();
	const [hydrated, setHydrated] = React.useState(false);
	const [error, setError] = useResettableError();
	const {
		contact: accountContact,
		loading: contactLoading,
		error: contactLoadError,
		refetch: refetchContact,
	} = useContactEmail();
	const [contactEmailDraft, setContactEmailDraft] = React.useState<
		string | null
	>(null);
	const contactVerified = accountContact?.source === "verified";
	const contactEmailValue = contactEmailDraft ?? accountContact?.email ?? "";
	const contactEmailInvalid =
		!contactVerified &&
		(contactLoading ||
			Boolean(contactLoadError) ||
			validateContactEmail(contactEmailValue) !== null);
	const contactEmailRef =
		contactEmailDraft !== null && !contactVerified
			? validateContactEmail(contactEmailValue)
			: null;
	const contactEmailError = contactEmailRef && refText(contactEmailRef);

	const [form, setForm] = React.useState<KycForm>(EMPTY_KYC_FORM);
	const [docs, setDocs] = React.useState<KycDocs>(EMPTY_KYC_DOCS);
	const [storeAddress, setStoreAddress] = React.useState<StoreAddressState>({
		countyCode: "",
		locality: "",
		detail: "",
	});
	const [storeContact, setStoreContact] =
		React.useState<StoreContact>(EMPTY_STORE_CONTACT);
	const [storeRetry, setStoreRetry] = React.useState(0);
	const [storeServerErrors, setStoreServerErrors] = React.useState<{
		contact: StoreContact;
		errors: StoreContactErrors;
	} | null>(null);
	const storeSaverRef = React.useRef(
		createStoreContactSaver({
			save: (update) => updateMyStore(update),
			defaults,
		}),
	);
	const storeFailedRef = React.useRef<StoreFormDraft | null>(null);
	const [storeFailedDraft, setStoreFailedDraft] =
		React.useState<StoreFormDraft | null>(null);
	const [storeSaving, setStoreSaving] = React.useState(false);
	const [busy, setBusy] = React.useState<string | null>(null);
	const discardPendingRef = React.useRef(false);
	const [discardInitiator, setDiscardInitiator] =
		React.useState<DiscardDraftInitiator | null>(null);
	const discardPending = discardInitiator !== null;
	const [banReg, setBanReg] = React.useState<BusinessLookup | null>(null);
	const [submitError, setSubmitError] = useResettableError();
	const [noticeRead, setNoticeRead] = React.useState(false);
	const [submitOk, setSubmitOk] = React.useState(false);
	const [lastSavedAt, setLastSavedAt] = React.useState<number | null>(null);
	const [saving, setSaving] = React.useState(false);
	const [saveFailed, setSaveFailed] = React.useState(false);
	const [serverFieldErrors, setServerFieldErrors] = React.useState<
		ServerFieldError[]
	>([]);

	const formRef = React.useRef(form);
	const docsRef = React.useRef(docs);
	formRef.current = form;
	docsRef.current = docs;
	const etagRef = React.useRef("");
	const baselineRef = React.useRef<KycForm>(EMPTY_KYC_FORM);
	const baselineDocsRef = React.useRef<KycDocs>(EMPTY_KYC_DOCS);
	const saveChainRef = React.useRef<Promise<void>>(Promise.resolve());
	const failedSnapshotRef = React.useRef<{
		form: KycForm;
		docs: KycDocs;
	} | null>(null);
	const resumeRef = React.useRef<CertificationSectionId | null>(null);
	const latestAppRef = React.useRef(application);
	latestAppRef.current = application;

	const adoptApplication = React.useCallback(
		(app: NonNullable<typeof application>) => {
			etagRef.current = app.etag;
			baselineRef.current = kycFormOf(app);
			baselineDocsRef.current = kycDocsOf(app);
		},
		[],
	);

	React.useEffect(() => {
		if (authStatus === "unknown") return;
		if (sellerLoading || kycLoading) return;
		if (hydrated) return;
		const prefill = storeDefaults(seller);
		setStoreAddress(prefill.address);
		setStoreContact(prefill.contact);
		storeSaverRef.current.adopt(seller?.store);
		if (application) {
			adoptApplication(application);
			const loaded = kycFormOf(application);
			setForm(loaded);
			setDocs(kycDocsOf(application));
			resumeRef.current = resumeSectionOf(application.missingFields);
		} else {
			setForm(withStoreDefaults(EMPTY_KYC_FORM, prefill.form));
		}
		if (kycLoadError) {
			setError(actionErrorText(kycLoadError, defaults));
		}
		setHydrated(true);
	}, [
		authStatus,
		sellerLoading,
		kycLoading,
		hydrated,
		seller,
		application,
		kycLoadError,
		adoptApplication,
		defaults,
	]);

	const certified = isStoreCertified(seller);
	const shownStatus = certified
		? KYCStatus.KYC_STATUS_APPROVED
		: application?.status;
	const editable = kycEditable(application);

	const router = useObservedRouter("seller_certifications");
	React.useEffect(() => {
		if (!hydrated) return;
		if (certified) {
			router.replace(EARNINGS_PATH);
		}
	}, [certified, hydrated, router]);

	const draftRequest = React.useCallback(
		(nextForm: KycForm, nextDocs: KycDocs) =>
			buildSaveKycDraftRequest({
				form: nextForm,
				docs: nextDocs,
				baseline: baselineRef.current,
				baselineDocs: baselineDocsRef.current,
				etag: etagRef.current || undefined,
			}),
		[],
	);

	const resolveConflict = useVersionConflict({
		reload: fetchMyKyc,
		adopt: (latest) => {
			latestAppRef.current = latest;
			setMyKyc(latest);
			if (!latest) {
				etagRef.current = "";
				baselineRef.current = EMPTY_KYC_FORM;
				baselineDocsRef.current = EMPTY_KYC_DOCS;
				return refText(errorRef("certification.cancelled"));
			}
			const previous = baselineRef.current;
			const previousDocs = baselineDocsRef.current;
			etagRef.current = latest.etag;
			baselineRef.current = kycFormOf(latest);
			baselineDocsRef.current = kycDocsOf(latest);
			setForm((current) =>
				mergeLatestForm(current, previous, kycFormOf(latest)),
			);
			setDocs((current) =>
				mergeLatestDocs(current, previousDocs, kycDocsOf(latest)),
			);
			return undefined;
		},
		notify: setError,
		notice: versionConflictText,
	});

	const cacheSaved = React.useCallback(
		(saved: NonNullable<typeof application>) => {
			latestAppRef.current = saved;
			setMyKyc(saved);
		},
		[setMyKyc],
	);

	const onSaveFailure = React.useCallback(
		(failure: SubmitError, sentForm: KycForm) => {
			switch (failure.kind) {
				case "conflict":
					return;
				case "fields": {
					const entries: ServerFieldError[] = [];
					const labels = new Set<string>();
					const documentNotices = new Set<string>();
					for (const [path, message] of Object.entries(failure.fields)) {
						const applicationPath = path.replace(/^application\./, "");
						const field = kycFieldOfPath(applicationPath);
						const notice =
							field === undefined
								? undefined
								: kycDocumentNotice(ut, applicationPath, field, message);
						if (notice) {
							documentNotices.add(notice);
							continue;
						}
						const key = kycFormKeyOfDraftPath(path);
						if (key) {
							entries.push({ key, value: String(sentForm[key]), message });
						}
						const label =
							field === undefined ? undefined : kycFieldLabel(ut, field);
						if (label) labels.add(label);
					}
					setServerFieldErrors(entries);
					const parts = [
						...(labels.size > 0
							? [
									refText(
										errorRef("certification.fieldsInvalid", {
											fields: [...labels].join(
												refText(errorRef("certification.listSeparator")),
											),
										}),
									),
								]
							: []),
						...documentNotices,
					];
					setError(
						parts.length > 0
							? parts.join(refText(errorRef("certification.sentenceSeparator")))
							: refText(errorRef("certification.someFieldInvalid")),
					);
					return;
				}
				case "message":
					setError(failure.message);
					return;
			}
		},
		[ut, refText],
	);

	const persist = React.useCallback(() => {
		const run = async () => {
			const sent = { form: formRef.current, docs: docsRef.current };
			const request = draftRequest(sent.form, sent.docs);
			if (!request) return;
			setSaving(true);
			try {
				const saved = await saveKycDraft(request);
				etagRef.current = saved.etag;
				baselineRef.current = baselineAfterSave(
					baselineRef.current,
					sent.form,
					request.updateMask?.paths ?? [],
				);
				const savedDocs = kycDocsOf(saved);
				baselineDocsRef.current = savedDocs;
				setDocs((current) => adoptSavedDocs(current, sent.docs, savedDocs));
				cacheSaved(saved);
				failedSnapshotRef.current = null;
				setSaveFailed(false);
				setServerFieldErrors([]);
				setLastSavedAt(Date.now());
			} catch (e) {
				const failure = classifySubmitError(
					e,
					defaults,
					SellerAppService.method.saveKYCDraft,
				);
				if (failure.kind === "conflict") {
					await resolveConflict();
				} else {
					failedSnapshotRef.current = sent;
					setSaveFailed(true);
					onSaveFailure(failure, sent.form);
				}
			} finally {
				setSaving(false);
			}
		};
		saveChainRef.current = saveChainRef.current.then(run, run);
		return saveChainRef.current;
	}, [draftRequest, resolveConflict, cacheSaved, onSaveFailure, defaults]);

	const storeDraft = React.useMemo<StoreFormDraft>(
		() => ({ contact: storeContact, address: storeAddress }),
		[storeContact, storeAddress],
	);
	const storeDraftRef = React.useRef(storeDraft);
	storeDraftRef.current = storeDraft;

	const resolveStoreConflict = useVersionConflict({
		reload: fetchMyStore,
		adopt: (latest) => {
			const next = storeSaverRef.current.rebase(
				storeDraftRef.current,
				latest.store,
			);
			setStoreContact(next.contact);
			setStoreAddress(next.address);
			return undefined;
		},
		notify: setError,
		notice: refText(errorRef("common.versionConflictStore")),
	});

	const flushStore = React.useCallback(async (): Promise<boolean> => {
		const draft = storeDraftRef.current;
		if (hasStoreContactErrors(storeContactErrors(draft.contact))) return false;
		setStoreSaving(true);
		let result: Awaited<ReturnType<typeof storeSaverRef.current.flush>>;
		try {
			result = await storeSaverRef.current.flush(draft);
		} finally {
			setStoreSaving(false);
		}
		switch (result.kind) {
			case "idle":
				return true;
			case "saved": {
				storeFailedRef.current = null;
				setStoreFailedDraft(null);
				setLastSavedAt(Date.now());
				setStoreServerErrors(null);
				void invalidateSelf();
				try {
					const fresh = await fetchMyKyc();
					latestAppRef.current = fresh;
					setMyKyc(fresh);
				} catch {}
				return true;
			}
			case "conflict":
				await resolveStoreConflict();
				setStoreRetry((n) => n + 1);
				return false;
			case "failed": {
				storeFailedRef.current = draft;
				setStoreFailedDraft(draft);
				const { failure } = result;
				if (failure.kind === "fields") {
					setStoreServerErrors({
						contact: draft.contact,
						errors: storeContactServerErrors(failure.fields),
					});
					setError(failure.message ?? Object.values(failure.fields)[0] ?? null);
				} else {
					setError(failure.message);
				}
				return false;
			}
		}
	}, [invalidateSelf, resolveStoreConflict, setMyKyc]);

	// biome-ignore lint/correctness/useExhaustiveDependencies: storeRetry 只用來在版本衝突之後重新排一次寫入
	React.useEffect(() => {
		if (!hydrated || !application || !editable) return;
		if (hasStoreContactErrors(storeContactErrors(storeDraft.contact))) return;
		if (storeSaverRef.current.pending(storeDraft) === null) return;
		if (storeFailedRef.current === storeDraft) return;
		const t = window.setTimeout(() => {
			void flushStore();
		}, 1000);
		return () => window.clearTimeout(t);
	}, [hydrated, application, editable, storeDraft, flushStore, storeRetry]);

	const hasUnsaved =
		application !== null && editable && draftRequest(form, docs) !== null;
	const storeFailed = storeFailedDraft === storeDraft;
	const storeAddressErr = storeAddressInputError(storeAddress);
	const storeDirty =
		hydrated &&
		application !== null &&
		editable &&
		(storeAddressErr !== undefined ||
			(!hasStoreContactErrors(storeContactErrors(storeDraft.contact)) &&
				storeSaverRef.current.pending(storeDraft) !== null));

	React.useEffect(() => {
		if (!hydrated || !application || !editable) return;
		if (draftRequest(form, docs) === null) return;
		const failed = failedSnapshotRef.current;
		if (failed && failed.form === form && failed.docs === docs) return;
		const t = window.setTimeout(() => {
			void persist();
		}, 1000);
		return () => window.clearTimeout(t);
	}, [hydrated, application, editable, form, docs, draftRequest, persist]);

	React.useEffect(() => {
		if (!hydrated || !resumeRef.current) return;
		const target = document.getElementById(`cert-${resumeRef.current}`);
		resumeRef.current = null;
		target?.scrollIntoView({ behavior: "smooth", block: "start" });
	}, [hydrated]);

	const adoptExisting = React.useCallback(async () => {
		try {
			const latest = await fetchMyKyc();
			latestAppRef.current = latest;
			setMyKyc(latest);
			if (!latest) {
				setError(refText(errorRef("certification.cancelled")));
				return;
			}
			const adopted = adoptExistingApplication(latest);
			etagRef.current = adopted.etag;
			baselineRef.current = adopted.baseline;
			baselineDocsRef.current = adopted.baselineDocs;
			setForm(adopted.form);
			setDocs(adopted.docs);
			resumeRef.current = resumeSectionOf(latest.missingFields);
		} catch (e) {
			setError(actionErrorText(e, defaults));
		}
	}, [setMyKyc, defaults, refText]);

	const startDraft = React.useCallback(
		async (sellerType: SellerType) => {
			setBusy("creating");
			setError(null);
			try {
				const defaults = storeDefaults(seller);
				const nextForm = withStoreDefaults(
					{ ...EMPTY_KYC_FORM, sellerType },
					defaults.form,
				);
				etagRef.current = "";
				baselineRef.current = EMPTY_KYC_FORM;
				baselineDocsRef.current = EMPTY_KYC_DOCS;
				const request = draftRequest(nextForm, EMPTY_KYC_DOCS);
				if (!request) throw new CodedError("seller.certificationDraftFailed");
				const saved = await saveKycDraft(request);
				adoptApplication(saved);
				baselineRef.current = baselineAfterSave(
					EMPTY_KYC_FORM,
					nextForm,
					request.updateMask?.paths ?? [],
				);
				setForm(nextForm);
				setDocs(kycDocsOf(saved));
				cacheSaved(saved);
			} catch (e) {
				const failure = classifySubmitError(
					e,
					defaults,
					SellerAppService.method.saveKYCDraft,
				);
				if (failure.kind === "conflict") {
					await adoptExisting();
				} else {
					setError(
						failure.kind === "fields"
							? refText(errorRef("certification.draftCreateFailed"))
							: failure.message,
					);
				}
			} finally {
				setBusy(null);
			}
		},
		[
			seller,
			draftRequest,
			adoptApplication,
			cacheSaved,
			adoptExisting,
			defaults,
			refText,
		],
	);

	React.useEffect(() => {
		if (!hydrated || application) return;
		const requested = searchParams?.get("type");
		if (requested !== "individual" && requested !== "business") return;
		void startDraft(requested as SellerType);
	}, [hydrated, application, searchParams, startDraft]);

	const applyBusinessLookup = React.useCallback((reg: BusinessLookup) => {
		setForm((prev) => ({
			...prev,
			companyName: reg.name || prev.companyName,
			companyRegisterDate: reg.registerDate || prev.companyRegisterDate,
			companyCountyCode: reg.locality
				? reg.administrativeArea
				: prev.companyCountyCode,
			companyLocality: reg.locality || prev.companyLocality,
			companyAddressLine: reg.addressLine || prev.companyAddressLine,
		}));
	}, []);

	const handleBanLookup = React.useCallback(
		async ({
			ban: explicitBan,
			silent = false,
		}: {
			ban?: string;
			silent?: boolean;
		} = {}) => {
			const ban = (explicitBan ?? form.taxId).trim();
			if (!/^\d{8}$/.test(ban)) {
				if (!silent) setError(refText(errorRef("certification.taxIdInvalid")));
				return;
			}
			setBusy("ban-lookup");
			if (!silent) setError(null);
			try {
				const reg = await lookupBusinessRegistration(ban);
				setBanReg(reg);
				if (reg) {
					applyBusinessLookup(reg);
				} else if (!silent) {
					setError(refText(errorRef("certification.registrationNotFound")));
				}
			} catch (e) {
				if (!silent) {
					setError(errorText(e, defaults));
				}
			} finally {
				setBusy(null);
			}
		},
		[applyBusinessLookup, form.taxId, defaults, refText],
	);

	const lastAutoBanRef = React.useRef("");
	React.useEffect(() => {
		if (form.sellerType !== "business") return;
		const ban = form.taxId.trim();
		if (ban.length < 8) {
			setBanReg(null);
			return;
		}
		if (!/^\d{8}$/.test(ban) || lastAutoBanRef.current === ban) return;
		const timer = window.setTimeout(() => {
			lastAutoBanRef.current = ban;
			void handleBanLookup({ ban, silent: true });
		}, 500);
		return () => window.clearTimeout(timer);
	}, [form.sellerType, form.taxId, handleBanLookup]);

	const handleAddDocument = async (file: File) => {
		setBusy("upload-doc");
		setError(null);
		try {
			const local = URL.createObjectURL(file);
			const result = await uploadSecureDocument(file, "supplement");
			setDocs((prev) => ({
				...prev,
				companyDocuments: [
					...prev.companyDocuments,
					{ assetId: "", stagedToken: result.stagedToken, preview: local },
				],
			}));
		} catch (e) {
			setError(actionErrorText(e, defaults));
		} finally {
			setBusy(null);
		}
	};

	const removeDocument = (idx: number) => {
		setDocs((prev) => ({
			...prev,
			companyDocuments: prev.companyDocuments.filter((_, i) => i !== idx),
		}));
	};

	const localContactErrors = storeContactErrors(storeContact);
	const contactErrors: StoreContactErrors =
		storeServerErrors && storeServerErrors.contact === storeContact
			? {
					nameErr:
						localContactErrors.nameErr ?? storeServerErrors.errors.nameErr,
					mobileErr:
						localContactErrors.mobileErr ?? storeServerErrors.errors.mobileErr,
					emailErr:
						localContactErrors.emailErr ?? storeServerErrors.errors.emailErr,
				}
			: localContactErrors;
	const issues = React.useMemo(
		() => kycIssueMessages(application),
		[application],
	);
	const errorOf = (key: keyof KycForm): string | null =>
		serverFieldErrors.find((e) => e.key === key && form[key] === e.value)
			?.message ??
		issues.form[key] ??
		null;
	const missingItems = React.useMemo(
		() => [
			...missingItemsOf(ut, application?.missingFields ?? []),
			...storeMissingItemsOf(ut, application?.missingStoreFields ?? []),
			...(!contactEmailInvalid
				? []
				: [{ sectionId: "confirm" as const, label: CONTACT_EMAIL_LABEL }]),
		],
		[ut, application, contactEmailInvalid],
	);

	const saveContactEmail = async (): Promise<boolean> => {
		if (contactVerified) return true;
		const email = contactEmailValue.trim().toLowerCase();
		if (
			accountContact?.source === "self-entered" &&
			accountContact.email === email
		) {
			return true;
		}
		try {
			await setContactEmail(email);
			await refetchContact();
			return true;
		} catch (e) {
			const failure = classifySubmitError(
				e,
				defaults,
				IdentityAppService.method.setContactEmail,
			);
			setSubmitError(
				failure.kind === "fields"
					? (Object.values(failure.fields)[0] ?? defaults(Code.InvalidArgument))
					: failure.kind === "message"
						? failure.message
						: defaults(Code.Aborted),
			);
			void refetchContact();
			return false;
		}
	};

	const finishSubmit = React.useCallback(async () => {
		setSubmitOk(true);
		void invalidateSelf();
		router.replace("/seller-center/dashboard");
	}, [invalidateSelf, router]);

	const handleSubmit = async () => {
		if (!application || !editable || !noticeRead) return;
		setBusy("submit");
		setSubmitError(null);
		try {
			if (hasStoreContactErrors(localContactErrors)) {
				setSubmitError(refText(errorRef("certification.contactInvalid")));
				return;
			}
			if (storeAddressErr) {
				setSubmitError(refText(storeAddressErr));
				return;
			}
			if (!(await flushStore())) {
				setSubmitError(refText(errorRef("certification.notSaved")));
				return;
			}
			if (contactEmailInvalid) {
				setSubmitError(
					contactEmailError ??
						refText(errorRef("certification.contactEmailMissing")),
				);
				return;
			}
			if (!(await saveContactEmail())) return;
			const current = latestAppRef.current;
			const stillMissing = [
				...missingItemsOf(ut, current?.missingFields ?? []),
				...storeMissingItemsOf(ut, current?.missingStoreFields ?? []),
			];
			if (stillMissing.length > 0) {
				setSubmitError(
					refText(
						errorRef("certification.missingFields", {
							fields: stillMissing
								.map((item) => item.label)
								.join(refText(errorRef("certification.listSeparator"))),
						}),
					),
				);
				return;
			}

			await persist();
			if (draftRequest(formRef.current, docsRef.current) !== null) {
				setSubmitError(refText(errorRef("certification.notSaved")));
				return;
			}
			const submitted = await submitKyc(
				etagRef.current,
				acceptancesOf(KYC_AGREEMENT_KINDS),
			);
			setMyKyc(submitted);
			await finishSubmit();
		} catch (e) {
			const failure = classifySubmitError(
				e,
				defaults,
				SellerAppService.method.submitKYC,
			);
			if (isAgreementOutdated(e)) {
				setNoticeRead(false);
				setSubmitError(refText(AGREEMENT_OUTDATED_NOTICE));
			} else if (isContactEmailRequired(e)) {
				void refetchContact();
				setSubmitError(
					failure.kind === "message"
						? failure.message
						: defaults(Code.FailedPrecondition),
				);
			} else if (failure.kind === "conflict") {
				await resolveConflict();
				setSubmitError(versionConflictText);
			} else if (failure.kind === "fields") {
				const labels = Object.keys(failure.fields)
					.map((path) => {
						const field = kycFieldOfPath(path);
						return field === undefined ? undefined : kycFieldLabel(ut, field);
					})
					.filter((label): label is string => Boolean(label));
				setSubmitError(
					labels.length > 0
						? refText(
								errorRef("certification.missingFields", {
									fields: [...new Set(labels)].join(
										refText(errorRef("certification.listSeparator")),
									),
								}),
							)
						: (failure.message ??
								refText(errorRef("certification.submitFailed"))),
				);
				setMyKyc(await fetchMyKyc());
			} else if (ConnectError.from(e).code === Code.FailedPrecondition) {
				let missing: readonly StoreField[] = [];
				try {
					const fresh = await fetchMyKyc();
					latestAppRef.current = fresh;
					setMyKyc(fresh);
					missing = fresh?.missingStoreFields ?? [];
				} catch {
					missing = [];
				}
				setSubmitError(
					submitPreconditionMessage(ut, refText, missing, failure.message),
				);
			} else {
				setSubmitError(failure.message);
			}
		} finally {
			setBusy(null);
		}
	};

	const handleCancel = async (initiator: DiscardDraftInitiator) => {
		if (!application || discardPendingRef.current) return;
		const confirmText =
			initiator === "withdraw"
				? "確定要取消審核中的申請？取消後可以重新填寫並送出。"
				: "確定要捨棄目前的認證草稿？已上傳資料會清除。";
		if (!window.confirm(confirmText)) return;
		discardPendingRef.current = true;
		setDiscardInitiator(initiator);
		setError(null);
		try {
			await cancelKyc(etagRef.current);
			void invalidateSelf();
			latestAppRef.current = null;
			setServerFieldErrors([]);
			setMyKyc(null);
			etagRef.current = "";
			baselineRef.current = EMPTY_KYC_FORM;
			baselineDocsRef.current = EMPTY_KYC_DOCS;
			setForm(withStoreDefaults(EMPTY_KYC_FORM, storeDefaults(seller).form));
			setDocs(EMPTY_KYC_DOCS);
			setSubmitOk(false);
		} catch (e) {
			const failure = classifySubmitError(
				e,
				defaults,
				SellerAppService.method.cancelKYC,
			);
			if (failure.kind === "conflict") {
				await resolveConflict();
			} else {
				setError(errorText(e, defaults));
			}
		} finally {
			discardPendingRef.current = false;
			setDiscardInitiator(null);
		}
	};

	const formMainRef = React.useRef<HTMLElement | null>(null);
	const handleAnchorClick = React.useCallback(
		(
			event: React.MouseEvent<HTMLAnchorElement>,
			sectionId: CertificationSectionId,
		) => {
			event.preventDefault();
			const target = formMainRef.current?.querySelector<HTMLElement>(
				`#cert-${sectionId}`,
			);
			if (!target) return;

			target.scrollIntoView({ behavior: "smooth", block: "start" });
			window.history.replaceState(
				null,
				"",
				`${window.location.pathname}${window.location.search}#cert-${sectionId}`,
			);
		},
		[],
	);

	if (!hydrated) {
		return (
			<div className="seller-cert">
				<p className="seller-cert__loading">載入中…</p>
			</div>
		);
	}

	const platformApproved = platformReviewCompleted(onboarding);

	if (certified || (application !== null && !editable) || submitOk) {
		return (
			<div className="seller-cert">
				<header className="seller-cert__head">
					<BackLink fallbackHref={EARNINGS_PATH} className="seller-cert__back">
						<AppIcon name="arrow-left" size={16} />
						返回
					</BackLink>
					<h1>商家認證</h1>
				</header>
				<PlatformReviewSection
					application={application}
					status={shownStatus}
					submitted={submitOk}
					cancelling={discardInitiator === "withdraw"}
					onCancel={() => void handleCancel("withdraw")}
				/>
				<PaymentAccountSection
					platformApproved={platformApproved}
					task={paymentAccountTask(onboarding)}
					summary={{
						loading: onboardingLoading,
						error: onboarding ? null : onboardingError,
						refetch: refetchOnboarding,
					}}
				/>
				{certified && (
					<section className="seller-card">
						<header className="seller-card__head">
							<h2>下一步</h2>
						</header>
						<ul className="seller-cert__next">
							<li>
								<Link href={EARNINGS_PATH}>{tEarnings("backTo")}</Link>
							</li>
							<li>
								<Link href="/seller-center/products/new">新增第一個商品</Link>
							</li>
						</ul>
					</section>
				)}
			</div>
		);
	}

	if (!application) {
		return (
			<div className="seller-cert seller-cert--shell">
				<aside className="seller-cert__panel">
					<BackLink fallbackHref={EARNINGS_PATH} className="seller-cert__back">
						<AppIcon name="arrow-left" size={16} />
						返回
					</BackLink>
					<div className="seller-cert__panel-mark" aria-hidden="true">
						<BrandLogo variant="mark" />
					</div>
					<small className="seller-cert__panel-eyebrow">Hawkr · 商家認證</small>
					<h1 className="seller-cert__panel-title">選擇商家類型開始認證</h1>
					<p className="seller-cert__panel-lede">{tCertification("intro")}</p>
				</aside>
				<section className="seller-cert__main">
					{error && (
						<p className="seller-cert__error" role="alert">
							{error}
						</p>
					)}
					<TypePicker
						value={form.sellerType}
						onChange={(v) => setForm((prev) => ({ ...prev, sellerType: v }))}
						onStart={() => void startDraft(form.sellerType)}
						busy={busy === "creating"}
					/>
				</section>
			</div>
		);
	}

	const sellerType = kycTypeOf(application) ?? form.sellerType;
	const sections = visibleSections(sellerType);
	const rejection = application.lastRejection;
	const outstandingIssues = application.outstandingIssues;
	const needsResubmit = rejection !== undefined;
	const rejectedTitle = optionalText(
		ut,
		sellerKYCStatus(KYCStatus.KYC_STATUS_REJECTED),
	);
	const canDiscard = kycDraftDiscardable(application);

	return (
		<div className="seller-cert seller-cert--shell seller-cert--form-shell">
			<aside className="seller-cert__panel seller-cert__panel--form">
				<BackLink fallbackHref={EARNINGS_PATH} className="seller-cert__back">
					<AppIcon name="arrow-left" size={16} />
					返回
				</BackLink>
				<div className="seller-cert__panel-mark" aria-hidden="true">
					<BrandLogo variant="mark" />
				</div>
				<small className="seller-cert__panel-eyebrow">Hawkr · 商家認證</small>
				<h1 className="seller-cert__panel-title">
					{sellerType === "business" ? "企業用戶認證" : "個人賣家認證"}
				</h1>
				<p className="seller-cert__panel-lede">
					一頁完成所有資料 — 系統會自動暫存草稿，可隨時離開回來繼續。
				</p>

				<nav className="seller-cert__panel-anchors" aria-label="認證表單區塊">
					<ol>
						{sections.map((s, idx) => (
							<li key={s.id}>
								<a
									href={`#cert-${s.id}`}
									onClick={(event) => handleAnchorClick(event, s.id)}
								>
									<span className="seller-cert__panel-anchors-num">
										{idx + 1}
									</span>

									{s.label.replace(/^\d+\.\s*/, "")}
								</a>
							</li>
						))}
					</ol>
				</nav>

				<div className="seller-cert__panel-summary">
					<strong>尚需補齊</strong>
					{missingItems.length === 0 ? (
						<small className="is-ok">
							所有必填皆已完成
							<AppIcon name="check" size={14} fill />
						</small>
					) : (
						<>
							<small>{missingItems.length} 項待填</small>
							<ul className="seller-cert__missing-list" aria-label="待填欄位">
								{missingItems.map((item) => (
									<li key={`${item.sectionId}-${item.label}`}>
										<a
											href={`#cert-${item.sectionId}`}
											onClick={(event) =>
												handleAnchorClick(event, item.sectionId)
											}
										>
											<span>{SECTION_LABELS[item.sectionId]}</span>
											<strong>{item.label}</strong>
										</a>
									</li>
								))}
							</ul>
						</>
					)}
				</div>

				<footer className="seller-cert__panel-footer">
					<SaveIndicator
						dirty={
							hasUnsaved ||
							saving ||
							storeSaving ||
							(storeDirty && !storeFailed && storeAddressErr === undefined)
						}
						failed={storeFailed || storeAddressErr !== undefined}
						lastSavedAt={lastSavedAt}
					/>
					{canDiscard && (
						<Button
							variant="bordered"
							color="default"
							size="sm"
							className="seller-cert__type-switch"
							onClick={() => void handleCancel("type-switch")}
							disabled={busy === "submit" || discardPending}
							isLoading={discardInitiator === "type-switch"}
							loadingLabel="捨棄草稿中…"
						>
							更換商家類型 / 重新開始
						</Button>
					)}
				</footer>
			</aside>

			<section
				ref={formMainRef}
				className="seller-cert__main seller-cert__main--form"
			>
				<div className="seller-cert__form-scroll">
					{needsResubmit && rejectedTitle && (
						<section className="seller-cert__status is-danger is-rejected">
							<strong>{rejectedTitle}</strong>
							<p>請查看退件原因並編輯後重新送出。</p>
							{rejection && (
								<p>{rejection.reason || "請重新確認並提交完整資料。"}</p>
							)}
							{outstandingIssues.map((issue, i) => (
								<p key={`${issue.field}-${issue.documentAssetId}-${i}`}>
									{kycFieldLabel(ut, issue.field) ?? "其他"}：{issue.message}
								</p>
							))}
						</section>
					)}
					{error && (
						<p className="seller-cert__error" role="alert">
							{error}
						</p>
					)}

					<form
						className="seller-cert__form"
						onSubmit={(e) => {
							e.preventDefault();
							void handleSubmit();
						}}
					>
						{sellerType === "business" && (
							<SectionCompany
								form={form}
								setForm={setForm}
								onLookupBan={() => void handleBanLookup()}
								banReg={banReg}
								banLooking={busy === "ban-lookup"}
								errorOf={errorOf}
							/>
						)}
						<SectionOther
							contactErrors={contactErrors}
							addressErr={storeAddressErr && refText(storeAddressErr)}
							storeContact={storeContact}
							setStoreContact={setStoreContact}
							storeAddress={storeAddress}
							setStoreAddress={setStoreAddress}
						/>

						{sellerType === "business" && (
							<SectionDocuments
								docs={docs.companyDocuments}
								issues={issues}
								busy={busy}
								onAddDocument={handleAddDocument}
								onRemoveDocument={removeDocument}
							/>
						)}

						<section
							className="seller-card seller-cert__form-section"
							id="cert-confirm"
						>
							<header>
								<h2>確認送出</h2>
								<p>身分與銀行帳號會在審核通過後，由金流商收集，平台不經手。</p>
							</header>
							<ContactEmailField
								contact={accountContact}
								loading={contactLoading}
								loadFailed={contactLoadError !== null}
								value={contactEmailValue}
								error={contactEmailError}
								disabled={busy === "submit"}
								onChange={setContactEmailDraft}
								onRetry={() => void refetchContact()}
							/>
							<div className="flex flex-col gap-2">
								<AgreementCheckbox
									checked={noticeRead}
									disabled={busy === "submit"}
									onChange={setNoticeRead}
									before="我已閱讀"
									linkText="賣家身分認證個人資料蒐集告知事項"
									href={agreementUrl(AgreementKind.KYC_PRIVACY_NOTICE)}
								/>
							</div>
						</section>

						{submitError && (
							<p className="seller-cert__error" role="alert">
								{submitError}
							</p>
						)}
					</form>
				</div>

				<div
					className="seller-cert__bar"
					role="toolbar"
					aria-label="認證表單操作"
				>
					<div className="seller-cert__bar-meta">
						{missingItems.length > 0 ? (
							<>
								<strong>尚需 {missingItems.length} 項必填</strong>
								<span>
									{missingItems
										.slice(0, 3)
										.map((item) => item.label)
										.join("、")}
									{missingItems.length > 3 ? "…" : ""}
								</span>
							</>
						) : (
							<strong>
								所有必填欄位已完成
								<AppIcon name="check" size={14} fill />
							</strong>
						)}
					</div>
					<div className="seller-cert__bar-actions">
						{canDiscard && (
							<Button
								variant="bordered"
								color="danger"
								onClick={() => void handleCancel("action-bar")}
								disabled={busy === "submit" || discardPending}
								isLoading={discardInitiator === "action-bar"}
								loadingLabel="捨棄草稿中…"
							>
								捨棄草稿
							</Button>
						)}
						<Button
							onClick={() => void handleSubmit()}
							disabled={
								busy === "submit" ||
								discardPending ||
								missingItems.length > 0 ||
								!noticeRead ||
								storeAddressErr !== undefined ||
								(hasUnsaved && !saveFailed) ||
								saving
							}
							isLoading={busy === "submit"}
							loadingLabel="送出認證中…"
						>
							送出認證
						</Button>
					</div>
				</div>
			</section>
		</div>
	);
}

function TypePicker({
	value,
	onChange,
	onStart,
	busy,
}: {
	value: SellerType;
	onChange: (v: SellerType) => void;
	onStart: () => void;
	busy: boolean;
}) {
	const storefrontText = useTranslations("content.storefront");
	return (
		<section className="seller-card seller-cert__step-card">
			<h2>選擇商家類型</h2>
			<p>選擇後將建立認證草稿，可隨時暫存進度。</p>
			<div className="seller-cert__type-grid">
				<button
					type="button"
					className={`seller-cert__type-card ${value === "individual" ? "is-active" : ""}`}
					onClick={() => onChange("individual")}
				>
					<TypePickerIndividualIcon />
					<strong>個人賣家</strong>
					<small>{storefrontText("certIndividual")}</small>
				</button>
				<button
					type="button"
					className={`seller-cert__type-card ${value === "business" ? "is-active" : ""}`}
					onClick={() => onChange("business")}
				>
					<TypePickerBusinessIcon />
					<strong>企業用戶</strong>
					<small>以行號或公司名義販售（需統一編號）</small>
					<small>需公司資訊與統一編號</small>
				</button>
			</div>
			<footer>
				<Button
					onClick={onStart}
					disabled={busy}
					isLoading={busy}
					loadingLabel="建立認證草稿中…"
				>
					開始填寫
				</Button>
			</footer>
		</section>
	);
}

function TypePickerIndividualIcon() {
	return <AppIcon name="user" size={48} />;
}

function TypePickerBusinessIcon() {
	return <AppIcon name="work" size={48} />;
}

function SaveIndicator({
	dirty,
	failed,
	lastSavedAt,
}: {
	dirty: boolean;
	failed: boolean;
	lastSavedAt: number | null;
}) {
	if (failed) {
		return (
			<span className="seller-cert__save-state is-dirty">店家資料尚未儲存</span>
		);
	}
	if (dirty) {
		return <span className="seller-cert__save-state is-dirty">儲存中…</span>;
	}
	if (!lastSavedAt) return null;
	const ago = Math.floor((Date.now() - lastSavedAt) / 1000);
	const label =
		ago < 5
			? "剛剛已儲存"
			: ago < 60
				? `${ago} 秒前已儲存`
				: `${Math.floor(ago / 60)} 分鐘前已儲存`;
	return <span className="seller-cert__save-state is-clean">{label}</span>;
}

function useKycFieldLabel(): (field: KYCField) => string {
	const ut = useUiText();
	return (field) => kycFieldLabel(ut, field) ?? "";
}

function SectionCompany({
	form,
	setForm,
	onLookupBan,
	banReg,
	banLooking,
	errorOf,
}: {
	form: KycForm;
	setForm: React.Dispatch<React.SetStateAction<KycForm>>;
	onLookupBan: () => void;
	banReg: BusinessLookup | null;
	banLooking: boolean;
	errorOf: ErrorOf;
}) {
	const storefrontText = useTranslations("content.storefront");
	const fieldLabel = useKycFieldLabel();
	return (
		<section
			className="seller-card seller-cert__form-section seller-cert__form-section--company"
			id="cert-company"
			aria-busy={banLooking}
		>
			<header>
				<h2>公司資訊</h2>
				<p>輸入統編後可自動帶入公司名稱、地址與設立日期。</p>
			</header>
			<div className="seller-cert__grid">
				<div className="seller-cert__ban-row">
					<TextField
						label={fieldLabel(KYCField.KYC_FIELD_BUSINESS_TAX_ID)}
						value={form.taxId}
						onChange={(v) =>
							setForm((p) => ({
								...p,
								taxId: v.replace(/\D/g, "").slice(0, 8),
							}))
						}
						hint="輸入 8 位數字會自動查詢，也可按「查詢」重試"
						error={errorOf("taxId")}
						required
					/>
					<div className="seller-cert__ban-action">
						<Button
							variant="bordered"
							color="default"
							onClick={onLookupBan}
							disabled={banLooking || form.taxId.length !== 8}
							isLoading={banLooking}
							loadingLabel="查詢公司資料中…"
						>
							查詢
						</Button>
					</div>
				</div>
				{banReg && (
					<p className="seller-cert__hint">
						查得 <strong>{banReg.name}</strong>，登記日{" "}
						{banReg.registerDate || "—"}
					</p>
				)}
				<TextField
					label={fieldLabel(KYCField.KYC_FIELD_BUSINESS_COMPANY_NAME)}
					value={form.companyName}
					onChange={(v) => setForm((p) => ({ ...p, companyName: v }))}
					error={errorOf("companyName")}
					required
				/>
				<DatePicker
					label={fieldLabel(KYCField.KYC_FIELD_BUSINESS_COMPANY_REGISTER_DATE)}
					variant="bordered"
					size="lg"
					value={form.companyRegisterDate}
					errorMessage={errorOf("companyRegisterDate")}
					onChange={(v) => setForm((p) => ({ ...p, companyRegisterDate: v }))}
					maxDate={new Date().toISOString().slice(0, 10)}
				/>
				<AddressFields
					required={false}
					administrativeAreaLabel="公司縣市"
					localityLabel="公司鄉鎮市區"
					regionCode={SELLER_COUNTRY_REGION_CODE}
					administrativeArea={form.companyCountyCode}
					locality={form.companyLocality}
					onChange={(next) =>
						setForm((p) => ({
							...p,
							companyCountyCode: next.administrativeArea,
							companyLocality: next.locality,
						}))
					}
				/>
				<TextField
					label={fieldLabel(KYCField.KYC_FIELD_BUSINESS_COMPANY_ADDRESS)}
					value={form.companyAddressLine}
					onChange={(v) => setForm((p) => ({ ...p, companyAddressLine: v }))}
					error={errorOf("companyAddressLine")}
				/>
				<TextField
					label={fieldLabel(KYCField.KYC_FIELD_BUSINESS_COMPANY_PHONE)}
					value={form.companyPhone}
					onChange={(v) => setForm((p) => ({ ...p, companyPhone: v }))}
					error={errorOf("companyPhone")}
				/>
				<TextField
					label={fieldLabel(KYCField.KYC_FIELD_PRODUCT_TYPE)}
					value={form.productType}
					onChange={(v) => setForm((p) => ({ ...p, productType: v }))}
					hint={storefrontText("certProductHint")}
					error={errorOf("productType")}
				/>
			</div>
			{banLooking && (
				<div
					className="seller-cert__company-loading"
					role="status"
					aria-live="polite"
					aria-label="正在查詢並整理公司資料"
				>
					<div className="seller-cert__company-loading-content">
						<div
							className="seller-cert__company-loading-mark"
							aria-hidden="true"
						>
							<BrandLogoLoader size="fit" />
						</div>
						<strong>正在查詢公司資料</strong>
						<span>完成後會自動帶入公司名稱、設立日期與地址</span>
					</div>
				</div>
			)}
		</section>
	);
}

function SectionOther({
	contactErrors,
	addressErr,
	storeContact,
	setStoreContact,
	storeAddress,
	setStoreAddress,
}: {
	contactErrors: StoreContactErrors;
	addressErr: string | undefined;
	storeContact: StoreContact;
	setStoreContact: React.Dispatch<React.SetStateAction<StoreContact>>;
	storeAddress: StoreAddressState;
	setStoreAddress: React.Dispatch<React.SetStateAction<StoreAddressState>>;
}) {
	const refText = useErrorRefText();
	const nameErr = storeContactErrorText(refText, contactErrors.nameErr);
	const mobileErr = storeContactErrorText(refText, contactErrors.mobileErr);
	const emailErr = storeContactErrorText(refText, contactErrors.emailErr);

	return (
		<section className="seller-card seller-cert__form-section" id="cert-other">
			<header>
				<h2>商家營運資訊</h2>
				<p>店家地址會同步到你的店鋪頁。</p>
			</header>
			<div className="seller-cert__grid">
				<TextField
					label="聯絡人姓名"
					value={storeContact.contactName}
					onChange={(v) => setStoreContact((p) => ({ ...p, contactName: v }))}
					hint={nameErr ?? "最多 50 字，會寫入商店設定"}
					error={nameErr}
				/>
				<TextField
					label="聯絡人手機"
					value={storeContact.contactMobile}
					onChange={(v) =>
						setStoreContact((p) => ({
							...p,
							contactMobile: v.replace(/\D/g, "").slice(0, 10),
						}))
					}
					hint={mobileErr ?? "09 開頭的 10 碼手機號碼"}
					error={mobileErr}
				/>
				<TextField
					label="客服電子信箱"
					type="email"
					value={storeContact.supportEmail}
					onChange={(v) => setStoreContact((p) => ({ ...p, supportEmail: v }))}
					hint={emailErr ?? "買家與平台的客服聯絡會寄到這個信箱"}
					error={emailErr}
					required
				/>
				<AddressFields
					administrativeAreaLabel="商家所在縣市"
					localityLabel="商家鄉鎮市區"
					regionCode={SELLER_COUNTRY_REGION_CODE}
					administrativeArea={storeAddress.countyCode}
					locality={storeAddress.locality}
					onChange={(next) =>
						setStoreAddress((p) => ({
							...p,
							countyCode: next.administrativeArea,
							locality: next.locality,
						}))
					}
				/>
				<TextField
					label="店家地址"
					value={storeAddress.detail}
					onChange={(v) => setStoreAddress((p) => ({ ...p, detail: v }))}
					hint={addressErr}
					error={addressErr}
					required
				/>
			</div>
		</section>
	);
}

function SectionDocuments({
	docs,
	issues,
	busy,
	onAddDocument,
	onRemoveDocument,
}: {
	docs: KycDoc[];
	issues: KycIssueMessages;
	busy: string | null;
	onAddDocument: (file: File) => void;
	onRemoveDocument: (idx: number) => void;
}) {
	const storefrontText = useTranslations("content.storefront");
	return (
		<section
			className="seller-card seller-cert__form-section"
			id="cert-documents"
		>
			<header>
				<h2>補充文件（選填）</h2>
				<p>{storefrontText("certDocuments")}</p>
			</header>
			{issues.companyDocuments && (
				<p className="seller-cert__error" role="alert">
					{issues.companyDocuments}
				</p>
			)}
			<div className="seller-cert__upload-grid">
				{docs.map((doc, i) => (
					<ImageUploader
						key={`${doc.assetId || doc.stagedToken}-${i}`}
						variant="compact"
						size="md"
						value={doc.preview}
						error={issues.companyDocumentByAsset[doc.assetId]}
						crop="photo"
						onPick={(f) => onAddDocument(f)}
						onClear={() => onRemoveDocument(i)}
					/>
				))}
				<ImageUploader
					variant="compact"
					size="md"
					value=""
					uploading={busy === "upload-doc"}
					crop="photo"
					onPick={(f) => onAddDocument(f)}
					hint="新增文件"
				/>
			</div>
		</section>
	);
}

function ContactEmailField({
	contact,
	loading,
	loadFailed,
	value,
	error,
	disabled,
	onChange,
	onRetry,
}: {
	contact: AccountContactEmail | null;
	loading: boolean;
	loadFailed: boolean;
	value: string;
	error: string | null;
	disabled: boolean;
	onChange: (v: string) => void;
	onRetry: () => void;
}) {
	const defaults = useDefaultErrorText();
	if (loading) return null;
	if (loadFailed) {
		return (
			<div className="seller-cert__field" role="alert">
				<span>{CONTACT_EMAIL_LABEL}</span>
				<small>{defaults(Code.Internal)}</small>
				<Button variant="bordered" size="sm" onClick={onRetry}>
					重新載入
				</Button>
			</div>
		);
	}
	if (contact?.source === "verified") {
		return (
			<div className="seller-cert__field">
				<span>{CONTACT_EMAIL_LABEL}</span>
				<strong>{contact.email}</strong>
				<small>{CONTACT_EMAIL_HINT}</small>
			</div>
		);
	}
	return (
		<TextField
			label={CONTACT_EMAIL_LABEL}
			type="email"
			value={value}
			onChange={onChange}
			hint={CONTACT_EMAIL_HINT}
			error={error}
			required
			disabled={disabled}
		/>
	);
}

function TextField({
	label,
	value,
	onChange,
	type = "text",
	hint,
	error,
	required,
	readOnly,
	disabled,
}: {
	label: string;
	value: string;
	onChange: (v: string) => void;
	type?: string;
	hint?: string;
	error?: string | null;
	required?: boolean;
	readOnly?: boolean;
	disabled?: boolean;
}) {
	return (
		<Input
			floatingLabel
			variant="bordered"
			size="lg"
			label={label}
			value={value}
			type={type}
			onChange={(e) => onChange(e.target.value)}
			isRequired={required}
			readOnly={readOnly}
			disabled={disabled}
			isInvalid={Boolean(error)}
			errorMessage={error || undefined}
			description={hint && !error ? hint : undefined}
		/>
	);
}

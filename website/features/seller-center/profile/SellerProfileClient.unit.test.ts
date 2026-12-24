// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	GetMyStoreResponseSchema,
	SellerCapability,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import messages from "@/messages/zh-TW.json";

type Init = Parameters<typeof create<typeof GetMyStoreResponseSchema>>[1];

const cache = vi.hoisted(() => {
	const listeners = new Set<() => void>();
	let current: unknown = null;
	return {
		get: () => current,
		set: (next: unknown) => {
			current = next;
			for (const listener of listeners) listener();
		},
		subscribe: (listener: () => void) => {
			listeners.add(listener);
			return () => listeners.delete(listener);
		},
	};
});

const mocks = vi.hoisted(() => ({
	mode: "seller" as "seller" | "delegated",
	sessionCapabilities: [] as number[],
	revalidate: vi.fn(),
	fetchProfile: vi.fn(),
	captureException: vi.fn(),
	invalidate: vi.fn(),
	updateMyStore: vi.fn(),
	fetchMyStore: vi.fn(),
	brandingProps: null as null | {
		onError: (m: string, cause?: unknown) => Promise<void> | void;
		onSaved: (written: { etag?: string }) => Promise<void> | void;
		readOnly?: boolean;
	},
	toastError: vi.fn(),
	toastSuccess: vi.fn(),
}));

vi.mock("@/lib/hooks/useSellerSelf", async () => {
	const react = await import("react");
	return {
		useSellerSelf: () => ({
			data: react.useSyncExternalStore(cache.subscribe, cache.get, cache.get),
			loading: false,
			error: null,
			refresh: async () => {},
		}),
		useInvalidateSellerSelf: () => mocks.invalidate,
	};
});
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "1", activeRole: "seller" }),
}));
vi.mock("@/lib/profile/repo", () => ({
	fetchProfile: mocks.fetchProfile,
}));
vi.mock("@sentry/nextjs", () => ({
	captureException: mocks.captureException,
}));
vi.mock("@/lib/feedback/toast", () => ({
	toast: { error: mocks.toastError, success: mocks.toastSuccess },
}));
const storefrontRepo = vi.hoisted(() => ({
	updateMyStore: (...args: unknown[]) => mocks.updateMyStore(...args),
	fetchMyStore: (...args: unknown[]) => mocks.fetchMyStore(...args),
}));
vi.mock("@/lib/seller-data/scope", () => ({
	useStorefrontRepo: () => storefrontRepo,
	useSellerDataScope: () => ({
		ownerStoreId: null,
		revalidatePublicProfile: mocks.revalidate,
		hasCapability: (capability: Capability) =>
			mocks.mode !== "delegated" ||
			mocks.sessionCapabilities.includes(capability),
		confirmMutation: async () => ({ ok: true }),
	}),
}));
vi.mock("@/features/seller/components/SellerProfileBranding", () => ({
	SellerProfileBranding: (props: {
		onError: (m: string, cause?: unknown) => Promise<void> | void;
		onSaved: (written: { etag?: string }) => Promise<void> | void;
		readOnly?: boolean;
	}) => {
		mocks.brandingProps = props;
		return null;
	},
}));
vi.mock("@/features/seller-center/profile/SellerShareCardPreview", () => ({
	default: () => null,
}));
vi.mock("@/features/seller-center/profile/CloseStoreSection", () => ({
	default: () => "close-store-section",
}));
vi.mock("@/components/shared/UploadLoadingIndicator", () => ({
	default: () => null,
}));
vi.mock("@/components/shared/address/AddressFields", () => ({
	AddressFields: () => null,
}));
vi.mock("@/components/ui", () => ({
	Input: ({
		label,
		value,
		onChange,
		readOnly,
		errorMessage,
	}: {
		label: string;
		value: string;
		onChange: React.ChangeEventHandler<HTMLInputElement>;
		readOnly?: boolean;
		errorMessage?: string;
	}) =>
		React.createElement(
			React.Fragment,
			null,
			React.createElement("input", {
				"aria-label": label,
				value,
				onChange,
				readOnly,
			}),
			errorMessage
				? React.createElement("span", { role: "alert" }, errorMessage)
				: null,
		),
	Textarea: ({
		label,
		value,
		onChange,
		readOnly,
	}: {
		label: string;
		value: string;
		onChange: React.ChangeEventHandler<HTMLTextAreaElement>;
		readOnly?: boolean;
	}) =>
		React.createElement("textarea", {
			"aria-label": label,
			value,
			onChange,
			readOnly,
		}),
}));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		type,
		disabled,
	}: {
		children: React.ReactNode;
		type?: "submit" | "button";
		disabled?: boolean;
	}) =>
		React.createElement(
			"button",
			{ type: type === "submit" ? "submit" : "button", disabled },
			children,
		),
}));

import { activeStatuses } from "@/lib/seller/capability-fixtures";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import SellerProfileClient from "./SellerProfileClient";

const render = (ui: React.ReactElement) =>
	renderWithoutIntl(ui, { wrapper: IntlTestWrapper });

function store(init: Init) {
	return create(GetMyStoreResponseSchema, init);
}

const FIRST: Init = {
	capabilities: activeStatuses([SellerCapability.STOREFRONT_WRITE]),
	store: {
		id: "1",
		storeName: "山田農場",
		description: "原本的介紹",
		etag: "e1",
		address: {
			regionCode: "TW",
			administrativeArea: "66000",
			locality: "66000290",
			addressLines: ["東關路一段 100 號"],
		},
	},
};

function mount() {
	const client = new QueryClient();
	return render(
		React.createElement(
			QueryClientProvider,
			{ client },
			React.createElement(SellerProfileClient),
		),
	);
}

function conflict() {
	return new ConnectError("stale", Code.Aborted, undefined, [
		{
			desc: ErrorInfoSchema,
			value: {
				reason: ErrorReason[ErrorReason.VERSION_CONFLICT],
				domain: "hawkr",
			},
		},
		{
			desc: LocalizedMessageSchema,
			value: { locale: "zh-TW", message: "資料已被更新" },
		},
	]);
}

async function save() {
	const button = await screen.findByRole("button", { name: "儲存商店資訊" });
	await waitFor(() =>
		expect((button as HTMLButtonElement).disabled).toBe(false),
	);
	fireEvent.click(button);
}

beforeEach(() => {
	mocks.mode = "seller";
	mocks.sessionCapabilities = [
		Capability.STOREFRONT_READ,
		Capability.STOREFRONT_WRITE,
	];
	mocks.revalidate.mockReset();
	mocks.revalidate.mockResolvedValue(undefined);
	mocks.fetchProfile.mockReset();
	mocks.fetchProfile.mockResolvedValue({ email: "owner@example.com" });
	mocks.captureException.mockReset();
	cache.set(store(FIRST));
	mocks.invalidate.mockReset();
	mocks.invalidate.mockResolvedValue(undefined);
	mocks.updateMyStore.mockReset();
	mocks.fetchMyStore.mockReset();
	mocks.fetchMyStore.mockImplementation(async () => cache.get());
	mocks.brandingProps = null;
	mocks.toastError.mockReset();
	mocks.toastSuccess.mockReset();
});

afterEach(() => cleanup());

const OWNER_LINE = "聯絡人姓名、手機與客服電子信箱由店主維護，代行時不顯示。";
const STORE_READ_ONLY = messages.errors.sellerProfile.storeReadOnly;
const SESSION_READ_ONLY = messages.errors.sellerProfile.sessionReadOnly;

function nameField() {
	return screen.findByLabelText("商店名稱") as Promise<HTMLInputElement>;
}

describe("SellerProfileClient delegated view", () => {
	it("replaces the three contact fields with one line and keeps the shop phone editable", async () => {
		mocks.mode = "delegated";
		mount();
		const phone = (await screen.findByLabelText(
			"商店電話",
		)) as HTMLInputElement;
		expect(phone.readOnly).toBe(false);
		expect(screen.getByText(OWNER_LINE)).toBeTruthy();
		for (const label of ["聯絡人姓名", "聯絡人手機", "客服電子信箱"])
			expect(screen.queryByLabelText(label)).toBeNull();
		expect(screen.queryByText("登入資訊")).toBeNull();
		expect(screen.queryByText("close-store-section")).toBeNull();
		expect(mocks.fetchProfile).not.toHaveBeenCalled();
	});

	it("shows the owner the contact fields, login information and close-store section", async () => {
		mount();
		expect(await screen.findByText("登入資訊")).toBeTruthy();
		expect(screen.getByLabelText("聯絡人姓名")).toBeTruthy();
		expect(screen.getByText("close-store-section")).toBeTruthy();
		expect(screen.queryByText(OWNER_LINE)).toBeNull();
	});

	it("is read-only for a delegate when the store capability is inactive", async () => {
		mocks.mode = "delegated";
		cache.set(store({ ...FIRST, capabilities: activeStatuses([]) }));
		mount();
		expect((await nameField()).readOnly).toBe(true);
		expect(mocks.brandingProps?.readOnly).toBe(true);
		expect(screen.getByText(STORE_READ_ONLY)).toBeTruthy();
		expect(screen.queryByRole("button", { name: "儲存商店資訊" })).toBeNull();
	});

	it("is read-only for a delegate whose session lacks storefront.write", async () => {
		mocks.mode = "delegated";
		mocks.sessionCapabilities = [Capability.STOREFRONT_READ];
		mount();
		expect((await nameField()).readOnly).toBe(true);
		expect(mocks.brandingProps?.readOnly).toBe(true);
		expect(screen.getByText(SESSION_READ_ONLY)).toBeTruthy();
		expect(screen.queryByRole("button", { name: "儲存商店資訊" })).toBeNull();
	});

	it("saves directly, sends no contact field and refreshes by session", async () => {
		mocks.mode = "delegated";
		mocks.updateMyStore.mockResolvedValue({ etag: "e2" });
		mount();
		fireEvent.change(await nameField(), { target: { value: "代行改名" } });
		await save();
		await waitFor(() => expect(mocks.toastSuccess).toHaveBeenCalled());
		expect(mocks.updateMyStore.mock.calls[0]?.[0]).toEqual({
			etag: "e1",
			storeName: "代行改名",
		});
		expect(mocks.revalidate).toHaveBeenCalledOnce();
	});

	it.each(["seller", "delegated"] as const)(
		"does not report a saved store as failed when the public page refresh fails (%s)",
		async (mode) => {
			mocks.mode = mode;
			mocks.updateMyStore.mockResolvedValue({ etag: "e2" });
			mocks.revalidate.mockRejectedValue(new Error("refresh failed"));
			mount();
			fireEvent.change(await nameField(), { target: { value: "代行改名" } });
			await save();
			await waitFor(() => expect(mocks.toastSuccess).toHaveBeenCalled());
			expect(mocks.toastError).not.toHaveBeenCalled();
			expect(mocks.captureException).toHaveBeenCalledOnce();
			expect(
				mocks.toastSuccess.mock.calls[0]?.[1]?.description,
			).toBeUndefined();
		},
	);

	it("refreshes the public page after an image change", async () => {
		mount();
		await nameField();
		await act(async () => {
			await mocks.brandingProps?.onSaved({ etag: "e2" });
		});
		expect(mocks.revalidate).toHaveBeenCalledOnce();
	});

	it("loads the latest version and says so when a delegate's save conflicts", async () => {
		mocks.mode = "delegated";
		mocks.updateMyStore.mockRejectedValue(conflict());
		mount();
		fireEvent.change(await nameField(), { target: { value: "代行改名" } });
		await save();
		await waitFor(() => expect(mocks.toastError).toHaveBeenCalled());
		expect(mocks.toastError.mock.calls[0]?.[0]).toBe(
			messages.errors.sellerProfile.changedElsewhere,
		);
		expect(mocks.fetchMyStore).toHaveBeenCalled();
	});
});

describe("SellerProfileClient writes", () => {
	it("sends the etag it loaded with only the edited field", async () => {
		mocks.updateMyStore.mockResolvedValue({ etag: "e2" });
		mount();

		fireEvent.change(await screen.findByLabelText("商店名稱"), {
			target: { value: "改過的店名" },
		});
		await save();

		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledOnce());
		expect(mocks.updateMyStore.mock.calls[0]?.[0]).toEqual({
			etag: "e1",
			storeName: "改過的店名",
		});
		await waitFor(() => expect(mocks.toastSuccess).toHaveBeenCalled());
	});

	it("writes the contact name, mobile and support email as store fields", async () => {
		mocks.updateMyStore.mockResolvedValue({ etag: "e2" });
		mount();

		fireEvent.change(await screen.findByLabelText("聯絡人姓名"), {
			target: { value: "王小明" },
		});
		fireEvent.change(screen.getByLabelText("聯絡人手機"), {
			target: { value: "0912345678" },
		});
		fireEvent.change(screen.getByLabelText("客服電子信箱"), {
			target: { value: "shop@example.com" },
		});
		await save();

		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledOnce());
		expect(mocks.updateMyStore.mock.calls[0]?.[0]).toEqual({
			etag: "e1",
			contactName: "王小明",
			contactMobile: "0912345678",
			supportEmail: "shop@example.com",
		});
	});

	it("does not send a malformed contact mobile or email", async () => {
		mount();

		fireEvent.change(await screen.findByLabelText("客服電子信箱"), {
			target: { value: "not-an-email" },
		});
		await save();

		expect(mocks.updateMyStore).not.toHaveBeenCalled();
	});

	it("shows the server's required-field error on the cleared contact field", async () => {
		mocks.updateMyStore.mockRejectedValue(
			new ConnectError("必填", Code.InvalidArgument, undefined, [
				{
					desc: BadRequestSchema,
					value: {
						fieldViolations: [
							{
								field: "store.contact_name",
								description: "必填",
								localizedMessage: { locale: "zh-TW", message: "必填" },
							},
						],
					},
				},
			]),
		);
		mount();

		fireEvent.change(await screen.findByLabelText("聯絡人姓名"), {
			target: { value: "" },
		});
		fireEvent.change(screen.getByLabelText("商店名稱"), {
			target: { value: "改過的店名" },
		});
		await save();

		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledOnce());
		expect(await screen.findByText("必填")).toBeTruthy();
		fireEvent.change(screen.getByLabelText("聯絡人姓名"), {
			target: { value: "王" },
		});
		await waitFor(() => expect(screen.queryByText("必填")).toBeNull());
	});

	it("uses the etag from its own write for the next write, not a refetched one", async () => {
		mocks.updateMyStore.mockResolvedValue({ etag: "e2" });
		mount();

		fireEvent.change(await screen.findByLabelText("商店名稱"), {
			target: { value: "第一次" },
		});
		await save();
		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledTimes(1));
		cache.set(
			store({
				...FIRST,
				store: { ...FIRST.store, etag: "e9", storeName: "第一次" },
			}),
		);
		await waitFor(() => expect(mocks.toastSuccess).toHaveBeenCalled());

		fireEvent.change(screen.getByLabelText("商店名稱"), {
			target: { value: "第二次" },
		});
		await save();
		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledTimes(2));
		expect(mocks.updateMyStore.mock.calls[1]?.[0]).toMatchObject({
			etag: "e2",
			storeName: "第二次",
		});
	});

	it("keeps the typed input on a version conflict, shows the latest store, and retries with its etag", async () => {
		mocks.updateMyStore
			.mockRejectedValueOnce(conflict())
			.mockResolvedValueOnce({ etag: "e3" });
		const latest = store({
			...FIRST,
			store: { ...FIRST.store, description: "別處改過的介紹", etag: "e2" },
		});
		mocks.fetchMyStore.mockResolvedValue(latest);
		mocks.invalidate.mockImplementation(async () => cache.set(latest));
		mount();

		const name = await screen.findByLabelText("商店名稱");
		fireEvent.change(name, { target: { value: "衝突時輸入的店名" } });
		await save();

		await waitFor(() => expect(mocks.toastError).toHaveBeenCalled());
		expect(mocks.toastError.mock.calls[0]?.[0]).toBe(
			messages.errors.sellerProfile.changedElsewhere,
		);
		expect((screen.getByLabelText("商店名稱") as HTMLInputElement).value).toBe(
			"衝突時輸入的店名",
		);
		await waitFor(() =>
			expect(
				(screen.getByLabelText("商店介紹") as HTMLTextAreaElement).value,
			).toBe("別處改過的介紹"),
		);

		await save();
		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledTimes(2));
		expect(mocks.updateMyStore.mock.calls[0]?.[0].etag).toBe("e1");
		expect(mocks.updateMyStore.mock.calls[1]?.[0]).toEqual({
			etag: "e2",
			storeName: "衝突時輸入的店名",
		});
	});

	it("retries with the latest etag after a conflict even when the cache already held it", async () => {
		mocks.updateMyStore
			.mockRejectedValueOnce(conflict())
			.mockResolvedValueOnce({ etag: "e10" });
		mount();

		fireEvent.change(await screen.findByLabelText("商店名稱"), {
			target: { value: "輸入的店名" },
		});
		cache.set(store({ ...FIRST, store: { ...FIRST.store, etag: "e9" } }));
		await save();
		await waitFor(() => expect(mocks.toastError).toHaveBeenCalled());
		await save();

		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledTimes(2));
		expect(mocks.updateMyStore.mock.calls[0]?.[0].etag).toBe("e1");
		expect(mocks.updateMyStore.mock.calls[1]?.[0]).toEqual({
			etag: "e9",
			storeName: "輸入的店名",
		});
	});

	it("adopts the latest etag when a logo or cover write conflicts, keeping typed input", async () => {
		mocks.updateMyStore.mockResolvedValue({ etag: "e12" });
		mount();
		const name = await screen.findByLabelText("商店名稱");
		fireEvent.change(name, { target: { value: "輸入的店名" } });
		cache.set(store({ ...FIRST, store: { ...FIRST.store, etag: "e11" } }));

		await React.act(async () => {
			await mocks.brandingProps?.onError("上傳失敗", conflict());
		});
		expect(mocks.toastError.mock.calls[0]?.[0]).toBe(
			messages.errors.sellerProfile.changedElsewhere,
		);
		expect((screen.getByLabelText("商店名稱") as HTMLInputElement).value).toBe(
			"輸入的店名",
		);
		await save();

		await waitFor(() => expect(mocks.updateMyStore).toHaveBeenCalledOnce());
		expect(mocks.updateMyStore.mock.calls[0]?.[0]).toEqual({
			etag: "e11",
			storeName: "輸入的店名",
		});
	});

	it("shows the server message for other failures and keeps the input", async () => {
		mocks.updateMyStore.mockRejectedValue(
			new ConnectError("no", Code.InvalidArgument, undefined, [
				{
					desc: LocalizedMessageSchema,
					value: { locale: "zh-TW", message: "店名太長" },
				},
			]),
		);
		mount();

		fireEvent.change(await screen.findByLabelText("商店名稱"), {
			target: { value: "改過的店名" },
		});
		await save();

		await waitFor(() => expect(mocks.toastError).toHaveBeenCalled());
		expect(mocks.toastError.mock.calls[0]?.[1]).toEqual({
			description: "店名太長",
		});
		expect((screen.getByLabelText("商店名稱") as HTMLInputElement).value).toBe(
			"改過的店名",
		);
	});

	it("店名、商店介紹與得獎紀錄都可編輯", async () => {
		mount();

		expect(
			((await screen.findByLabelText("商店名稱")) as HTMLInputElement).readOnly,
		).toBe(false);
		expect(
			(screen.getByLabelText("商店介紹") as HTMLTextAreaElement).readOnly,
		).toBe(false);
		expect(
			(screen.getByLabelText("得獎紀錄 / 店鋪亮點") as HTMLInputElement)
				.readOnly,
		).toBe(false);
	});

	it("is read-only without STOREFRONT_WRITE: no save button and no image upload", async () => {
		cache.set(
			store({
				store: FIRST.store,
				capabilities: activeStatuses([SellerCapability.ACCOUNT_CLOSE]),
			}),
		);
		mount();

		const name = (await screen.findByLabelText("商店名稱")) as HTMLInputElement;
		expect(name.readOnly).toBe(true);
		expect(screen.queryByRole("button", { name: "儲存商店資訊" })).toBeNull();
		expect(mocks.brandingProps?.readOnly).toBe(true);
	});
});

import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { createRouterTransport, type ServiceImpl } from "@connectrpc/connect";
import {
	type CreateProductRequest,
	ProductStatus,
	SellerCatalogAppService,
	SellerProductSchema,
	type SetProductStatusRequest,
	type UpdateProductRequest,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	push: vi.fn(),
	replace: vi.fn(),
	upload: vi.fn(),
}));

vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "1", activeRole: "seller" }),
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push: mocks.push, replace: mocks.replace }),
}));
vi.mock("@/components/shared/BackLink", () => ({
	BackLink: ({ children }: { children: React.ReactNode }) =>
		React.createElement("a", { href: "#" }, children),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ children, href }: { children: React.ReactNode; href: string }) =>
		React.createElement("a", { href }, children),
}));
vi.mock("@/components/ui/ImageUploader", () => ({
	ImageUploader: ({ onPick }: { onPick?: (file: File) => void }) =>
		React.createElement("button", {
			type: "button",
			"data-testid": "uploader",
			onClick: () => onPick?.(new File(["x"], "x.png", { type: "image/png" })),
		}),
}));
vi.mock("@/features/seller/components/AiImageEnhanceDialog", () => ({
	default: () => null,
}));
vi.mock("@/components/ui/ImageCropDialog", () => ({
	ImageCropDialog: () => null,
}));
vi.mock("@/lib/catalog/public", () => ({
	listCategories: async () => [
		{
			id: "top-1",
			name: "Food",
			children: [
				{ id: "leaf-1", name: "Snacks", children: [] },
				{ id: "leaf-2", name: "Tea", children: [] },
			],
		},
	],
}));

import { createDelegatedScope } from "@/features/delegated-operations/state/delegated-scope";
import {
	type ScopeCapability,
	type SellerDataScope,
	SellerDataScopeProvider,
} from "@/lib/seller-data/scope";
import messages from "@/messages/zh-TW.json";
import { twd } from "@/tests/helpers/money";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import ProductEditorPage from "./ProductEditorPage";

const UUID4 =
	/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

vi.mock("@/lib/media/upload", async (original) => ({
	...(await original<typeof import("@/lib/media/upload")>()),
	createMediaUploadRepo: () => ({ uploadImageFile: mocks.upload }),
}));

type Handlers = Partial<ServiceImpl<typeof SellerCatalogAppService>>;

function sellerScope(
	handlers: Handlers,
	capabilities: readonly ScopeCapability[] = [
		Capability.PRODUCTS_WRITE,
		Capability.PRODUCTS_PUBLISH,
		"imageai.enhance",
	],
	fetchMyStore: () => Promise<unknown> = async () => ({
		store: { currencyCode: "TWD" },
	}),
): SellerDataScope {
	return {
		transport: createRouterTransport(({ service }) => {
			service(SellerCatalogAppService, handlers);
			service(SellerAppService, {
				getMyStore: fetchMyStore as ServiceImpl<
					typeof SellerAppService
				>["getMyStore"],
			});
		}),
		keys: {
			storefront: () => ["t", "storefront"],
			products: (params?: Record<string, unknown>) => [
				"t",
				"products",
				params ?? {},
			],
		},
		canRead: () => true,
		ownerStoreId: null,
		workspaceBase: "/seller-center",
		ownerStoreName: null,
		hasCapability: (c: ScopeCapability) => capabilities.includes(c),
	} as unknown as SellerDataScope;
}

function mount(scope: SellerDataScope, props: { productId?: string } = {}) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	const rendered = render(
		React.createElement(
			QueryClientProvider,
			{ client },
			React.createElement(SellerDataScopeProvider, {
				scope,
				children: React.createElement(ProductEditorPage, {
					...props,
					backHref: "/seller-center/products",
				}),
			}),
		),
		{ wrapper: IntlTestWrapper },
	);
	return { ...rendered, client };
}

async function mountCreate(scope: SellerDataScope) {
	const mounted = mount(scope);
	await screen.findByLabelText(/商品名稱/);
	return mounted;
}

function existing() {
	return create(SellerProductSchema, {
		id: "p-1",
		title: "Old title",
		categoryId: "leaf-1",
		status: ProductStatus.DRAFT,
		etag: "etag-1",
		axes: [{ name: "Color", values: ["Red", "Blue"] }],
		skus: [
			{ id: "k1", option1: "Red", price: twd(100), stockQty: 4 },
			{ id: "k2", option1: "Blue", price: twd(120), stockQty: 6 },
		],
		gallery: [{ assetId: "asset-1", alt: "" }],
	});
}

async function settle() {
	await act(async () => {
		await new Promise((resolve) => setTimeout(resolve, 60));
	});
}

function priceFields() {
	return screen.getAllByLabelText("售價（元）") as HTMLInputElement[];
}

beforeEach(() => {
	mocks.push.mockReset();
	mocks.replace.mockReset();
	mocks.upload.mockReset();
});
afterEach(cleanup);

describe("product editor", () => {
	it("create sends the option axes, SKU combinations, description blocks and a request id", async () => {
		const seen: CreateProductRequest[] = [];
		await mountCreate(
			sellerScope({
				createProduct(req) {
					seen.push(req);
					return { product: { id: "new-1", etag: "e0" } };
				},
			}),
		);

		fireEvent.change(screen.getByLabelText(/商品名稱/), {
			target: { value: "  Green tea  " },
		});
		await screen.findByRole("option", { name: "Food" });
		fireEvent.change(screen.getByLabelText(/商品分類（大類）/), {
			target: { value: "top-1" },
		});
		fireEvent.change(screen.getByLabelText(/商品分類（細項）/), {
			target: { value: "leaf-2" },
		});

		fireEvent.click(screen.getByRole("button", { name: "新增選項軸" }));
		fireEvent.change(screen.getByLabelText("選項名稱"), {
			target: { value: "Size" },
		});
		fireEvent.change(screen.getByLabelText("選項值 1"), {
			target: { value: "S" },
		});
		fireEvent.click(screen.getByRole("button", { name: "新增選項值" }));
		fireEvent.change(screen.getByLabelText("選項值 2"), {
			target: { value: "L" },
		});
		const prices = priceFields();
		expect(prices).toHaveLength(2);
		fireEvent.change(prices[0] as HTMLInputElement, {
			target: { value: "30" },
		});
		fireEvent.change(prices[1] as HTMLInputElement, {
			target: { value: "45" },
		});

		fireEvent.click(screen.getByRole("button", { name: "加入段落" }));
		fireEvent.change(screen.getByLabelText("段落內容"), {
			target: { value: "Fresh leaves" },
		});

		fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		await waitFor(() => expect(seen).toHaveLength(1));
		const req = seen[0] as CreateProductRequest;
		expect(req.requestId).toMatch(UUID4);
		expect(req.product?.title).toBe("Green tea");
		expect(req.product?.categoryId).toBe("leaf-2");
		expect(req.product?.axes.map((a) => [a.name, a.values])).toEqual([
			["Size", ["S", "L"]],
		]);
		expect(
			req.product?.skus.map((s) => [s.option1, s.option2, s.price]),
		).toEqual([
			["S", "", twd(30)],
			["L", "", twd(45)],
		]);
		expect(req.product?.description[0]?.block).toEqual({
			case: "paragraph",
			value: "Fresh leaves",
		});
		await waitFor(() =>
			expect(mocks.push).toHaveBeenCalledWith("/seller-center/products"),
		);
	});

	it("shows the load failure instead of the form when the store query fails, and retries", async () => {
		let failing = true;
		mount(
			sellerScope(
				{},
				[Capability.PRODUCTS_WRITE, Capability.PRODUCTS_PUBLISH],
				async () => {
					if (failing) throw new Error("store down");
					return { store: { currencyCode: "TWD" } };
				},
			),
		);
		const alert = await screen.findByRole("alert");
		expect(
			within(alert).getByRole("button", { name: "重新載入" }),
		).toBeTruthy();
		expect(screen.queryByLabelText(/商品名稱/)).toBeNull();
		expect(screen.queryByRole("button", { name: "儲存" })).toBeNull();
		failing = false;
		fireEvent.click(within(alert).getByRole("button", { name: "重新載入" }));
		expect(await screen.findByLabelText(/商品名稱/)).toBeTruthy();
	});

	it("shows the load failure when the store has no currency code", async () => {
		mount(
			sellerScope(
				{},
				[Capability.PRODUCTS_WRITE, Capability.PRODUCTS_PUBLISH],
				async () => ({
					store: { currencyCode: "" },
				}),
			),
		);
		await screen.findByRole("alert");
		expect(screen.queryByLabelText(/商品名稱/)).toBeNull();
	});

	it("does not send anything and lists the problems when required fields are missing", async () => {
		const seen: CreateProductRequest[] = [];
		await mountCreate(
			sellerScope({
				createProduct(req) {
					seen.push(req);
					return { product: { id: "x" } };
				},
			}),
		);
		fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		const alert = await screen.findByRole("alert");
		expect(within(alert).getByText("請輸入商品名稱。")).toBeTruthy();
		expect(seen).toHaveLength(0);
	});

	it("update sends the etag read with the product and the same SKU combinations", async () => {
		const seen: UpdateProductRequest[] = [];
		mount(
			sellerScope({
				getMyProduct: () => ({ product: existing() }),
				updateProduct(req) {
					seen.push(req);
					return { product: { id: "p-1", etag: "etag-2" } };
				},
			}),
			{ productId: "p-1" },
		);

		const title = (await screen.findByLabelText(
			/商品名稱/,
		)) as HTMLInputElement;
		await waitFor(() => expect(title.value).toBe("Old title"));
		fireEvent.change(title, { target: { value: "New title" } });
		fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		await waitFor(() => expect(seen).toHaveLength(1));
		const req = seen[0] as UpdateProductRequest;
		expect(req.productId).toBe("p-1");
		expect(req.etag).toBe("etag-1");
		expect(req.requestId).toMatch(UUID4);
		expect(req.product?.title).toBe("New title");
		expect(
			req.product?.skus.map((s) => [s.option1, s.price, s.initialStock]),
		).toEqual([
			["Red", twd(100), 4],
			["Blue", twd(120), 6],
		]);
		expect(req.product?.gallery[0]?.source).toEqual({
			case: "assetId",
			value: "asset-1",
		});
	});

	it("publishing saves first and then activates with the etag returned by the save", async () => {
		const updates: UpdateProductRequest[] = [];
		const statuses: SetProductStatusRequest[] = [];
		mount(
			sellerScope({
				getMyProduct: () => ({ product: existing() }),
				updateProduct(req) {
					updates.push(req);
					return {
						product: { id: "p-1", etag: "etag-2", status: ProductStatus.DRAFT },
					};
				},
				setProductStatus(req) {
					statuses.push(req);
					return {
						product: {
							id: "p-1",
							etag: "etag-3",
							status: ProductStatus.ACTIVE,
						},
					};
				},
			}),
			{ productId: "p-1" },
		);
		await screen.findByDisplayValue("Old title");
		fireEvent.click(screen.getByRole("button", { name: "上架" }));
		await waitFor(() => expect(statuses).toHaveLength(1));
		expect(updates[0]?.etag).toBe("etag-1");
		expect(statuses[0]?.etag).toBe("etag-2");
		expect(statuses[0]?.status).toBe(ProductStatus.ACTIVE);
	});

	it("hides publish and unpublish without the publish capability", async () => {
		mount(
			sellerScope({ getMyProduct: () => ({ product: existing() }) }, [
				Capability.PRODUCTS_WRITE,
			]),
			{ productId: "p-1" },
		);
		await screen.findByDisplayValue("Old title");
		expect(screen.getByRole("button", { name: "儲存" })).toBeTruthy();
		expect(screen.queryByRole("button", { name: "上架" })).toBeNull();
		expect(screen.queryByRole("button", { name: "下架" })).toBeNull();
	});

	it("hides every write action without the write capability and locks the fields", async () => {
		mount(sellerScope({ getMyProduct: () => ({ product: existing() }) }, []), {
			productId: "p-1",
		});
		const title = (await screen.findByDisplayValue(
			"Old title",
		)) as HTMLInputElement;
		expect(title.disabled).toBe(true);
		expect(screen.queryByRole("button", { name: "儲存" })).toBeNull();
		expect(screen.queryByRole("button", { name: "上架" })).toBeNull();
	});

	it("shows unpublish for an active product and archives it with the current etag", async () => {
		const statuses: SetProductStatusRequest[] = [];
		mount(
			sellerScope({
				getMyProduct: () => ({
					product: { ...existing(), status: ProductStatus.ACTIVE },
				}),
				setProductStatus(req) {
					statuses.push(req);
					return { product: { id: "p-1", etag: "etag-9" } };
				},
			}),
			{ productId: "p-1" },
		);
		await screen.findByDisplayValue("Old title");
		expect(screen.queryByRole("button", { name: "上架" })).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "下架" }));
		await waitFor(() => expect(statuses).toHaveLength(1));
		expect(statuses[0]?.status).toBe(ProductStatus.ARCHIVED);
		expect(statuses[0]?.etag).toBe("etag-1");
	});
});

describe("product editor fix round 2", () => {
	it("keeps the user's draft when the product is refetched in the background or the refetch fails", async () => {
		let fail = false;
		let version = 0;
		const { client } = mount(
			sellerScope({
				getMyProduct: () => {
					if (fail) throw new Error("boom");
					return {
						product: {
							...existing(),
							title: "Server title",
							etag: `etag-${version++}`,
						},
					};
				},
			}),
			{ productId: "p-1" },
		);
		const title = (await screen.findByDisplayValue(
			"Server title",
		)) as HTMLInputElement;
		fireEvent.change(title, { target: { value: "My edit" } });
		await client.refetchQueries();
		await settle();
		await waitFor(() =>
			expect(
				(screen.getByLabelText(/商品名稱/) as HTMLInputElement).value,
			).toBe("My edit"),
		);
		fail = true;
		await client.refetchQueries();
		await settle();
		expect((screen.getByLabelText(/商品名稱/) as HTMLInputElement).value).toBe(
			"My edit",
		);
		expect(screen.queryByRole("button", { name: "重新載入" })).toBeNull();
	});

	it("saves unsaved edits before archiving", async () => {
		const calls: string[] = [];
		const updates: UpdateProductRequest[] = [];
		const statuses: SetProductStatusRequest[] = [];
		mount(
			sellerScope({
				getMyProduct: () => ({
					product: { ...existing(), status: ProductStatus.ACTIVE },
				}),
				updateProduct(req) {
					calls.push("update");
					updates.push(req);
					return {
						product: {
							id: "p-1",
							etag: "etag-2",
							status: ProductStatus.ACTIVE,
						},
					};
				},
				setProductStatus(req) {
					calls.push("status");
					statuses.push(req);
					return { product: { id: "p-1", etag: "etag-3" } };
				},
			}),
			{ productId: "p-1" },
		);
		const title = await screen.findByDisplayValue("Old title");
		fireEvent.change(title, { target: { value: "Edited before archive" } });
		fireEvent.click(screen.getByRole("button", { name: "下架" }));
		await waitFor(() => expect(statuses).toHaveLength(1));
		expect(calls).toEqual(["update", "status"]);
		expect(updates[0]?.product?.title).toBe("Edited before archive");
		expect(statuses[0]?.etag).toBe("etag-2");
	});

	it("blocks save and publish while an image upload is still running", async () => {
		let finish: (v: { previewUrl: string; stagedToken: string }) => void =
			() => {};
		mocks.upload.mockReturnValue(
			new Promise((resolve) => {
				finish = resolve;
			}),
		);
		await mountCreate(sellerScope({}));
		fireEvent.click(screen.getAllByTestId("uploader")[0] as HTMLElement);
		await waitFor(() =>
			expect(
				(screen.getByRole("button", { name: "儲存" }) as HTMLButtonElement)
					.disabled,
			).toBe(true),
		);
		expect(
			(screen.getByRole("button", { name: "上架" }) as HTMLButtonElement)
				.disabled,
		).toBe(true);
		expect(screen.getByText(/圖片上傳中/)).toBeTruthy();
		finish({ previewUrl: "blob:x", stagedToken: "tok" });
		await waitFor(() =>
			expect(
				(screen.getByRole("button", { name: "儲存" }) as HTMLButtonElement)
					.disabled,
			).toBe(false),
		);
	});

	it("moves the create page to the edit route when publishing fails after the product was created", async () => {
		mocks.upload.mockResolvedValue({
			previewUrl: "blob:x",
			stagedToken: "tok",
		});
		const creates: CreateProductRequest[] = [];
		await mountCreate(
			sellerScope({
				createProduct(req) {
					creates.push(req);
					return { product: { id: "new-1", etag: "e0" } };
				},
				setProductStatus() {
					throw new Error("conflict");
				},
			}),
		);
		fireEvent.change(screen.getByLabelText(/商品名稱/), {
			target: { value: "Green tea" },
		});
		await screen.findByRole("option", { name: "Food" });
		fireEvent.change(screen.getByLabelText(/商品分類（大類）/), {
			target: { value: "top-1" },
		});
		fireEvent.change(screen.getByLabelText(/商品分類（細項）/), {
			target: { value: "leaf-2" },
		});
		fireEvent.change(priceFields()[0] as HTMLInputElement, {
			target: { value: "30" },
		});
		fireEvent.click(screen.getAllByTestId("uploader")[0] as HTMLElement);
		await waitFor(() =>
			expect(
				(screen.getByRole("button", { name: "上架" }) as HTMLButtonElement)
					.disabled,
			).toBe(false),
		);
		fireEvent.click(screen.getByRole("button", { name: "上架" }));
		await waitFor(() =>
			expect(mocks.replace).toHaveBeenCalledWith(
				"/seller-center/products/new-1/edit",
			),
		);
		expect(creates).toHaveLength(1);
	});

	it("keeps an alt text typed while the block image is uploading", async () => {
		let finish: (v: { previewUrl: string; stagedToken: string }) => void =
			() => {};
		mocks.upload.mockReturnValue(
			new Promise((resolve) => {
				finish = resolve;
			}),
		);
		await mountCreate(sellerScope({}));
		fireEvent.click(screen.getByRole("button", { name: "加入圖片" }));
		const uploaders = screen.getAllByTestId("uploader");
		fireEvent.click(uploaders[uploaders.length - 1] as HTMLElement);
		const alt = screen.getByLabelText(/圖片替代文字/) as HTMLInputElement;
		fireEvent.change(alt, { target: { value: "typed during upload" } });
		finish({ previewUrl: "blob:y", stagedToken: "tok2" });
		await settle();
		await waitFor(() =>
			expect(
				(screen.getByLabelText(/圖片替代文字/) as HTMLInputElement).value,
			).toBe("typed during upload"),
		);
	});
});

describe("product editor AI image enhance", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it("is offered in the seller scope", async () => {
		await mountCreate(sellerScope({}));
		expect(screen.getByRole("button", { name: "AI 美化後上傳" })).toBeTruthy();
	});

	it("is hidden in the delegated scope, which does not forward the image AI service", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn(
				async (input: RequestInfo | URL) =>
					new Response(
						String(input instanceof Request ? input.url : input).endsWith(
							"SellerAppService/GetMyStore",
						)
							? JSON.stringify({ store: { id: "4", currencyCode: "TWD" } })
							: "{}",
						{ status: 200, headers: { "content-type": "application/json" } },
					),
			),
		);
		const scope = createDelegatedScope({
			actingNotice: "notice",
			storeId: "4",
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			identity: {
				sessionId: "s",
				adminId: "a",
				storeId: "4",
				issuedAt: "",
				revision: 1,
			},
			summary: null,
			capabilities: [
				Capability.PRODUCTS_WRITE,
				Capability.PRODUCTS_PUBLISH,
				Capability.MEDIA_UPLOAD,
			],
		});
		await mountCreate(scope);
		expect(screen.getByRole("button", { name: "儲存" })).toBeTruthy();
		expect(screen.queryByRole("button", { name: "AI 美化後上傳" })).toBeNull();
	});
});

describe("product editor in the delegated scope", () => {
	beforeEach(() => {
		window.history.pushState(
			null,
			"",
			"/adm/0196a2b0-0000-7000-8000-000000000001/products",
		);
	});

	afterEach(() => {
		vi.unstubAllGlobals();
		window.history.pushState(null, "", "/");
	});

	it("reads and writes through the delegated Connect forwarder, never the seller transport", async () => {
		const calls: { url: string; sessionId: string | null }[] = [];
		vi.stubGlobal(
			"fetch",
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				calls.push({
					url: String(input instanceof Request ? input.url : input),
					sessionId: new Headers(init?.headers).get("x-delegation-session"),
				});
				return new Response("{}", {
					status: 200,
					headers: { "content-type": "application/json" },
				});
			}),
		);
		const scope = createDelegatedScope({
			actingNotice: "notice",
			storeId: "4",
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			identity: {
				sessionId: "s",
				adminId: "a",
				storeId: "4",
				issuedAt: "",
				revision: 1,
			},
			summary: null,
			capabilities: [Capability.PRODUCTS_WRITE],
		});
		mount(scope, { productId: "p-1" });
		await waitFor(() => expect(calls.length).toBeGreaterThan(0));
		const first = calls.find((c) => c.url.includes("GetMyProduct"));
		expect(first?.url).toBe(
			"/adm/api/connect/hawkr.catalog.v1alpha1.SellerCatalogAppService/GetMyProduct",
		);
		expect(first?.sessionId).toBe("0196a2b0-0000-7000-8000-000000000001");
		expect(calls.every((c) => c.url.startsWith("/adm/api/connect/"))).toBe(
			true,
		);
	});
	it("renders the create form when the delegated store read returns the store currency", async () => {
		const calls: { url: string; sessionId: string | null }[] = [];
		vi.stubGlobal(
			"fetch",
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				const url = String(input instanceof Request ? input.url : input);
				calls.push({
					url,
					sessionId: new Headers(init?.headers).get("x-delegation-session"),
				});
				return new Response(
					url.endsWith("SellerAppService/GetMyStore")
						? JSON.stringify({ store: { id: "4", currencyCode: "TWD" } })
						: "{}",
					{ status: 200, headers: { "content-type": "application/json" } },
				);
			}),
		);
		const scope = createDelegatedScope({
			actingNotice: "notice",
			storeId: "4",
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			identity: {
				sessionId: "s",
				adminId: "a",
				storeId: "4",
				issuedAt: "",
				revision: 1,
			},
			summary: null,
			capabilities: [Capability.PRODUCTS_WRITE, Capability.STOREFRONT_READ],
		});
		await mountCreate(scope);
		expect(screen.getByRole("button", { name: "儲存" })).toBeTruthy();
		expect(
			screen.queryByText(messages.errors.storefront.productLoadFailed),
		).toBeNull();
		const read = calls.find((c) =>
			c.url.endsWith("SellerAppService/GetMyStore"),
		);
		expect(read?.url).toBe(
			"/adm/api/connect/hawkr.seller.v1alpha1.SellerAppService/GetMyStore",
		);
		expect(read?.sessionId).toBe("0196a2b0-0000-7000-8000-000000000001");
	});
});

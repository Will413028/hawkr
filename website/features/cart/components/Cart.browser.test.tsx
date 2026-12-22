import { create } from "@bufbuild/protobuf";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	CartLineSchema,
	CartLineUnavailabilitySchema,
	CartLineUnavailableReason,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import {
	StoreCardSchema,
	StoreCardStatus,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { screen, within } from "@testing-library/dom";
import { cleanup } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { AddressPickerSheet } from "@/components/shared/AddressPickerSheet";
import { ViewTransitions } from "@/components/shared/view-transitions";
import Button from "@/components/ui/Button";
import {
	cartSellerKeyOf,
	selectCartItem,
	selectCartSeller,
} from "@/features/cart/cartSelection";
import { type Address, addressText } from "@/lib/addresses/repo";
import type { CartLine, CartStoreGroup } from "@/lib/cart";
import type { CartAvailableCoupon } from "@/lib/coupons/repo";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import {
	expectAbsent,
	expectTextContains,
	required,
	waitFor,
} from "@/tests/browser/dom";
import { renderWithIntl } from "@/tests/browser/render";
import "@/styles/features/cart.css";
import "@/styles/components/sheet.css";
import { minorUnits } from "@/lib/money/minor-units";
import { twd } from "@/tests/helpers/money";
import { AddressTargetRow } from "./AddressTargetRow";
import { CartPageHeader } from "./CartPageHeader";
import { CartProductTile } from "./CartProductTile";
import { CouponSelectionSheet } from "./CouponSelectionSheet";
import { SellerGroupCard } from "./SellerGroupCard";

vi.mock("@/lib/intl/use-router", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/lib/intl/use-router")>();
	const { staticRouter } = await import("@/tests/browser/static-router");
	return { ...actual, useRouter: () => staticRouter };
});
vi.mock("@/lib/hooks/useQueryIdentity", { spy: true });

const line = (
	fields: Omit<Partial<CartLine>, "$typeName" | "$unknown"> &
		Pick<CartLine, "skuId" | "title">,
) => {
	const availableQuantity = fields.availableQuantity ?? 8;
	const maxQuantity = fields.maxQuantity ?? availableQuantity;
	const maxQuantityMessage =
		fields.maxQuantityMessage ??
		(maxQuantity > 0
			? create(LocalizedMessageSchema, {
					locale: "zh-TW",
					message: `這個商品規格目前只剩 ${maxQuantity} 件`,
				})
			: undefined);
	return create(CartLineSchema, {
		productId: `product-${fields.skuId}`,
		quantity: 1,
		availableQuantity,
		maxQuantity,
		maxQuantityMessage,
		...fields,
	});
};

const products: CartLine[] = [
	line({
		skuId: "preview-rice",
		title: "預覽商品・花蓮小農香米",
		price: twd(280),
		compareAtPrice: twd(320),
		quantity: 2,
		availableQuantity: 8,
		maxQuantity: 8,
		skuName: "1 公斤／包",
	}),
	line({
		skuId: "preview-fish",
		title: "預覽商品・東海岸鮮凍去刺魚片家庭分享組・獨立真空包裝",
		price: twd(1280),
		quantity: 1,
		availableQuantity: 3,
		maxQuantity: 3,
		skuName: "200 公克 × 6 包／組",
	}),
];

const unavailable: CartLine = line({
	skuId: "preview-unavailable",
	title: "預覽商品・本週限定蔬菜箱",
	quantity: 1,
	availableQuantity: 0,
	maxQuantity: 0,
	unavailability: create(CartLineUnavailabilitySchema, {
		reason: CartLineUnavailableReason.OUT_OF_STOCK,
	}),
});

const previewSellers = [
	{
		sellerStoreId: "preview-seller-a",
		sellerName: "預覽店家・花蓮食材選物",
		sellerCity: "花蓮縣",
		sellerDistrict: "壽豐鄉",
	},
	{
		sellerStoreId: "preview-seller-b",
		sellerName: "預覽店家・範例蔬果合作社",
		sellerCity: "臺中市",
		sellerDistrict: "后里區",
	},
];
const sellerProducts: CartLine[] = [
	{
		...products[0],
		skuId: "preview-a-rice",
	},
	{
		...products[1],
		skuId: "preview-a-fish",
	},
	{
		...products[0],
		skuId: "preview-b-produce",
		title: "預覽商品・當季蔬果家庭箱",
	},
	{
		...products[1],
		skuId: "preview-b-eggs",
		title: "預覽商品・冷藏放牧雞蛋十入盒",
	},
];

function previewGroup(
	seller: (typeof previewSellers)[number],
	lines: CartLine[],
	selected: Record<string, boolean> = {},
): CartStoreGroup {
	return create(CartStoreGroupSchema, {
		store: create(StoreCardSchema, {
			id: seller.sellerStoreId,
			storeCode: seller.sellerStoreId,
			name: seller.sellerName,
			status: StoreCardStatus.OPEN,
			regionCode: "",
			administrativeArea: "",
			locality: "",
		}),
		lines,
		selectedSubtotal: twd(
			lines.reduce(
				(sum, item) =>
					sum +
					(selected[item.skuId] && item.price
						? minorUnits(item.price) * BigInt(item.quantity)
						: BigInt(0)),
				BigInt(0),
			),
		),
	});
}

function guestSellerPreview() {
	const identity = vi.mocked(useQueryIdentity);
	identity.mockReturnValue({ accountId: null, activeRole: null });
	return () => identity.mockRestore();
}
function SellerSelectionPreview() {
	const [queryClient] = useState(
		() =>
			new QueryClient({
				defaultOptions: { queries: { retry: false, gcTime: 0 } },
			}),
	);
	const [groups, setGroups] = useState<CartStoreGroup[]>([
		previewGroup(previewSellers[0], sellerProducts.slice(0, 2)),
		previewGroup(previewSellers[1], sellerProducts.slice(2)),
	]);
	const [selected, setSelected] = useState<Record<string, boolean>>({
		"preview-a-rice": true,
	});
	const [drafts, setDrafts] = useState<Record<string, string>>({});
	const [notice, setNotice] = useState("");
	const items = groups.flatMap((group) => group.lines);
	const activeItem = items.find((item) => selected[item.skuId]);
	const activeGroupIndex = groups.findIndex((group) =>
		group.lines.some((item) => item.skuId === activeItem?.skuId),
	);
	const activeSeller =
		activeGroupIndex < 0
			? null
			: cartSellerKeyOf(groups[activeGroupIndex], activeGroupIndex);
	function removeItems(ids: string[], message: string) {
		const removed = new Set(ids);
		setGroups((current) =>
			current
				.map((group) => ({
					...group,
					lines: group.lines.filter((item) => !removed.has(item.skuId)),
				}))
				.filter((group) => group.lines.length > 0),
		);
		setSelected((current) =>
			Object.fromEntries(
				Object.entries(current).filter(([skuId]) => !removed.has(skuId)),
			),
		);
		setNotice(message);
	}
	function updateQuantity(item: CartLine, next: number) {
		const quantity = Math.max(0, Math.min(item.maxQuantity, next));
		if (quantity === 0) removeItems([item.skuId], `已移除 ${item.title}`);
		else
			setGroups((current) =>
				current.map((group) => ({
					...group,
					lines: group.lines.map((row) =>
						row.skuId === item.skuId ? { ...row, quantity } : row,
					),
				})),
			);
		setDrafts((current) => {
			const nextDrafts = { ...current };
			delete nextDrafts[item.skuId];
			return nextDrafts;
		});
	}
	return (
		<QueryClientProvider client={queryClient}>
			<div className="catalog-stack" style={{ maxWidth: 1000 }}>
				{groups.map((sourceGroup, groupIndex) => {
					const group = previewGroup(
						previewSellers.find(
							(seller) =>
								seller.sellerStoreId ===
								cartSellerKeyOf(sourceGroup, groupIndex),
						) ?? previewSellers[0],
						sourceGroup.lines,
						selected,
					);
					const groupKey = cartSellerKeyOf(group, groupIndex);
					return (
						<SellerGroupCard
							key={groupKey}
							group={group}
							groupKey={groupKey}
							isLocked={activeSeller !== null && activeSeller !== groupKey}
							selected={selected}
							editingQty={drafts}
							onToggleGroup={(key, next) =>
								setSelected((current) =>
									selectCartSeller(groups, current, key, next),
								)
							}
							onToggleItem={(item, next) =>
								setSelected((current) =>
									selectCartItem(groups, current, item, next),
								)
							}
							onChangeQty={(id, raw) =>
								setDrafts((current) => ({ ...current, [id]: raw }))
							}
							onCommitQty={(id) => {
								const item = items.find((row) => row.skuId === id);
								if (item)
									updateQuantity(item, Number(drafts[id] ?? item.quantity));
							}}
							onUpdateQty={updateQuantity}
							onSaveForLater={(item) =>
								removeItems([item.skuId], `已將 ${item.title} 移至稍後購買`)
							}
							onRemove={(item) =>
								removeItems([item.skuId], `已移除 ${item.title}`)
							}
						/>
					);
				})}
				<p role="status" aria-label="購物車通知" className="cart-type-support">
					{notice}
				</p>
			</div>
		</QueryClientProvider>
	);
}

const addresses: Address[] = [
	{
		id: "preview-home",
		etag: "preview",
		receiverName: "預覽收件人",
		receiverPhone: "0900000000",
		postalCode: "100",
		administrativeArea: "63000",
		locality: "63000050",
		addressLines: ["預覽路一段 100 號 12 樓（僅供元件預覽）"],
		isDefault: true,
	},
	{
		id: "preview-office",
		etag: "preview",
		receiverName: "預覽辦公室",
		receiverPhone: "0900000001",
		postalCode: "220",
		administrativeArea: "65000",
		locality: "65000010",
		addressLines: [
			"預覽大道二段 200 巷 12 弄 8 號 15 樓之 2，請交由管理室代收（僅供元件預覽）",
		],
		isDefault: false,
	},
];

const coupons: CartAvailableCoupon[] = [
	{
		id: "preview-coupon-1",
		templateId: "preview-coupon-available",
		hasStore: true,
		name: "預覽優惠券・訂單折抵",
		kind: "cash",
		discountAmount: 100,
		discountAmountExact: BigInt(100),
		estimatedDiscount: BigInt(100),
		thresholdAmount: 1000,
		thresholdAmountExact: BigInt(1000),
		expires_at: Date.UTC(2026, 11, 31),
	},
	{
		id: "preview-coupon-2",
		templateId: "preview-coupon-unavailable",
		hasStore: true,
		name: "預覽優惠券・滿額門檻尚未達到",
		kind: "cash",
		discountAmount: 200,
		discountAmountExact: BigInt(200),
		estimatedDiscount: BigInt(0),
		thresholdAmount: 3000,
		thresholdAmountExact: BigInt(3000),
		expires_at: Date.UTC(2026, 11, 31),
	},
];

function fixedPreviewDate() {
	const now = Date.now;
	Date.now = () => Date.UTC(2026, 8, 12, 4);
	return () => {
		Date.now = now;
	};
}

function CouponPreview() {
	const [open, setOpen] = useState(false);
	const [selected, setSelected] = useState<CartAvailableCoupon | null>(null);
	return (
		<>
			<Button size="lg" onClick={() => setOpen(true)}>
				選擇預覽優惠券
			</Button>
			<p role="status" aria-label="優惠券選擇" className="catalog-note">
				{selected ? `已選擇：${selected.name}` : "尚未選擇優惠券"}
			</p>
			<CouponSelectionSheet
				open={open}
				coupons={coupons}
				selectedTemplateId={selected?.templateId ?? null}
				orderAmount={BigInt(1500)}
				loading={false}
				onSelect={(coupon) => {
					setSelected(coupon);
					setOpen(false);
				}}
				onClear={() => setSelected(null)}
				onRetry={() => {}}
				onClose={() => setOpen(false)}
			/>
		</>
	);
}

function ProductRows({ items = products }: { items?: CartLine[] }) {
	const [rows, setRows] = useState(items);
	const [selected, setSelected] = useState(
		() => new Set(items.map((item) => item.skuId)),
	);
	const [drafts, setDrafts] = useState<Record<string, string | undefined>>({});
	const [notice, setNotice] = useState("");
	function changeQuantity(item: CartLine, next: number) {
		const quantity = Math.max(0, Math.min(item.maxQuantity, next));
		setRows((current) =>
			current.flatMap((row) =>
				row.skuId !== item.skuId
					? [row]
					: quantity
						? [{ ...row, quantity }]
						: [],
			),
		);
		setDrafts((current) => ({ ...current, [item.skuId]: undefined }));
	}
	return (
		<div className="cart-page__seller-group">
			<ul aria-label="購物車商品" style={{ padding: 0, margin: 0 }}>
				{rows.map((item) => (
					<CartProductTile
						key={item.skuId}
						item={item}
						isChecked={selected.has(item.skuId)}
						editingValue={drafts[item.skuId]}
						onCheck={(checked) =>
							setSelected((current) => {
								const next = new Set(current);
								if (checked) next.add(item.skuId);
								else next.delete(item.skuId);
								return next;
							})
						}
						onChangeQty={(raw) =>
							setDrafts((current) => ({ ...current, [item.skuId]: raw }))
						}
						onCommitQty={() =>
							changeQuantity(item, Number(drafts[item.skuId] ?? item.quantity))
						}
						onIncrement={() => changeQuantity(item, item.quantity + 1)}
						onDecrement={() => changeQuantity(item, item.quantity - 1)}
						onSaveForLater={() => {
							setRows((current) =>
								current.filter((row) => row.skuId !== item.skuId),
							);
							setNotice(`已將 ${item.title} 移至稍後購買`);
						}}
						onRemove={() => {
							setRows((current) =>
								current.filter((row) => row.skuId !== item.skuId),
							);
							setNotice(`已移除 ${item.title}`);
						}}
					/>
				))}
			</ul>
			<p role="status" aria-label="購物車通知" className="catalog-note">
				{notice}
			</p>
		</div>
	);
}

function AddressPreview() {
	const [selectedAddress, setSelectedAddress] = useState<string | null>(null);
	const [open, setOpen] = useState(false);
	const address = addresses.find((value) => value.id === selectedAddress);
	return (
		<>
			<AddressTargetRow
				label="收件地址"
				line={address ? addressText(address) : "請選擇收件地址"}
				missing={!address}
				onClick={() => setOpen(true)}
			/>
			<AddressPickerSheet
				open={open}
				addresses={addresses}
				selectedId={selectedAddress}
				returnPath="/cart"
				onSelect={setSelectedAddress}
				onClose={() => setOpen(false)}
			/>
		</>
	);
}

const cleanups: Array<() => void> = [];
afterEach(() => {
	cleanup();
	while (cleanups.length > 0) cleanups.pop()?.();
});
beforeEach(() => {
	expect(screen.queryByRole("dialog")).toBeNull();
});

function renderCart(
	ui: React.ReactNode,
	options: { textScale?: number; theme?: "light" | "dark" } = {},
) {
	return renderWithIntl(
		<ViewTransitions>
			<div className="cart-typography" style={{ maxWidth: 1000 }}>
				{ui}
			</div>
		</ViewTransitions>,
		{ textScale: options.textScale ?? 1, theme: options.theme },
	);
}

function narrow(width: number, ui: React.ReactNode) {
	return <div style={{ width, maxWidth: "100%" }}>{ui}</div>;
}

const dialogOpts = { timeout: 5000 };
const findDialog = (name: string | RegExp) =>
	screen.findByRole("dialog", { name }, dialogOpts);

async function expectMinHeight(element: Element, min: number) {
	await waitFor(() =>
		expect(element.getBoundingClientRect().height).toBeGreaterThanOrEqual(min),
	);
}

async function playProducts(container: HTMLElement) {
	const canvas = within(container);
	const name = products[0].title;
	const increase = canvas.getByRole("button", { name: `增加 ${name} 數量` });
	for (const button of container.querySelectorAll(
		".cart-tile__qty button, .cart-tile__actions button",
	)) {
		await waitFor(() => {
			const rect = button.getBoundingClientRect();
			expect(rect.height).toBeGreaterThanOrEqual(43.99);
			expect(rect.width).toBeGreaterThanOrEqual(43.99);
		});
	}
	await userEvent.click(increase);
	await expect
		.element(canvas.getByRole("spinbutton", { name: `${name} 數量` }))
		.toHaveValue(3);
	await userEvent.click(
		canvas.getByRole("button", { name: `減少 ${name} 數量` }),
	);
	await expect
		.element(canvas.getByRole("spinbutton", { name: `${name} 數量` }))
		.toHaveValue(2);
	const checkbox = canvas.getByRole("checkbox", { name: `選擇 ${name}` });
	checkbox.focus();
	await expect.element(checkbox).toHaveFocus();
	await userEvent.keyboard(" ");
	await expect.element(checkbox).not.toBeChecked();
	await userEvent.keyboard(" ");
	await expect.element(checkbox).toBeChecked();
}

async function expectProductTextScale(container: HTMLElement, scale: number) {
	await waitFor(() =>
		expect(
			document.documentElement.style.getPropertyValue("--hk-text-scale"),
		).toBe(String(scale)),
	);
	const productName = required(
		container.querySelector<HTMLElement>(".cart-tile__name"),
		".cart-tile__name",
	);
	const specification = required(
		container.querySelector<HTMLElement>(".cart-tile__spec"),
		".cart-tile__spec",
	);
	const quantity = required(
		container.querySelector<HTMLInputElement>(".cart-tile__qty input"),
		".cart-tile__qty input",
	);
	await waitFor(() => {
		expect(
			Number.parseFloat(getComputedStyle(productName).fontSize),
		).toBeCloseTo(16 * scale, 1);
		expect(
			Number.parseFloat(getComputedStyle(specification).fontSize),
		).toBeCloseTo(14 * scale, 1);
		expect(Number.parseFloat(getComputedStyle(quantity).fontSize)).toBeCloseTo(
			16 * scale,
			1,
		);
	});
	for (const text of container.querySelectorAll<HTMLElement>(
		".cart-tile__name, .cart-tile__spec, .cart-tile__actions",
	)) {
		expect(text.scrollWidth).toBeLessThanOrEqual(text.clientWidth + 1);
	}
}

function layoutBounds(root: HTMLElement, selector: string) {
	const element = root.querySelector(selector);
	if (!element) throw new Error(`Missing cart layout element: ${selector}`);
	return element.getBoundingClientRect();
}

function expectQuantityBesidePhoto(root: HTMLElement) {
	for (const tile of root.querySelectorAll<HTMLElement>(".cart-tile")) {
		const photo = layoutBounds(tile, ".cart-tile__thumb");
		const quantity = layoutBounds(tile, ".cart-tile__qty");
		expect(quantity.left).toBeGreaterThanOrEqual(photo.right);
		expect(quantity.top).toBeLessThan(photo.bottom);
		expect(quantity.bottom).toBeGreaterThan(photo.top);
		expect(tile.scrollWidth).toBeLessThanOrEqual(tile.clientWidth + 1);
	}
}

function expectSellerLinkInHeader(root: HTMLElement) {
	for (const header of root.querySelectorAll<HTMLElement>(
		".cart-page__seller-header",
	)) {
		const link = within(header).getByRole("link", { name: "賣家商店" });
		const name = layoutBounds(header, ".cart-page__seller-name");
		const target = link.getBoundingClientRect();
		expect(target.left).toBeGreaterThanOrEqual(name.right);
		expect(target.top).toBeLessThan(name.bottom);
		expect(target.bottom).toBeGreaterThan(name.top);
		expect(target.height).toBeGreaterThanOrEqual(43.99);
	}
}

async function playSellerSelection(container: HTMLElement) {
	const canvas = within(container);
	expectSellerLinkInHeader(container);
	const firstSeller = previewSellers[0];
	const secondSeller = previewSellers[1];
	const first = within(
		canvas.getByRole("region", { name: `${firstSeller.sellerName}購物車` }),
	);
	const secondRegion = canvas.getByRole("region", {
		name: `${secondSeller.sellerName}購物車`,
	});
	const second = within(secondRegion);
	const firstGroup = first.getByRole("checkbox", {
		name: `選取${firstSeller.sellerName}的全部商品`,
	});
	await expect.element(firstGroup).toBePartiallyChecked();
	await userEvent.click(firstGroup);
	await expect.element(firstGroup).toBeChecked();
	expect(getComputedStyle(secondRegion).opacity).toBe("1");
	const inactiveRow = within(
		required(
			second
				.getByRole("checkbox", { name: `選擇 ${sellerProducts[2].title}` })
				.closest("li"),
			"li",
		),
	);
	await expect.element(inactiveRow.getByRole("spinbutton")).toBeEnabled();
	await userEvent.click(
		inactiveRow.getByRole("button", {
			name: `增加 ${sellerProducts[2].title} 數量`,
		}),
	);
	await expect.element(inactiveRow.getByRole("spinbutton")).toHaveValue(3);
	await expect.element(firstGroup).toBeChecked();
	await userEvent.click(
		inactiveRow.getByRole("button", {
			name: `減少 ${sellerProducts[2].title} 數量`,
		}),
	);
	await expect.element(inactiveRow.getByRole("spinbutton")).toHaveValue(2);
	await expect
		.element(inactiveRow.getByRole("button", { name: "移除" }))
		.toBeEnabled();
	const saveLater = inactiveRow.getByRole("button", { name: "稍後買" });
	await expect.element(saveLater).toBeEnabled();
	await userEvent.hover(saveLater);
	const switchStore = second.getByRole("button", { name: "改選本店商品" });
	switchStore.focus();
	await expect.element(switchStore).toHaveFocus();
	await userEvent.keyboard("{Enter}");
	const secondGroup = () =>
		page
			.getByRole("region", {
				name: `${secondSeller.sellerName}購物車`,
				exact: true,
			})
			.getByRole("checkbox", {
				name: `選取${secondSeller.sellerName}的全部商品`,
				exact: true,
			});
	await expect.element(secondGroup()).toBeChecked();
	await expect.element(secondGroup()).toHaveFocus();
	for (const item of sellerProducts.slice(0, 2)) {
		const checkbox = first.getByRole("checkbox", {
			name: `選擇 ${item.title}`,
		});
		await expect.element(checkbox).not.toBeChecked();
		await expect.element(checkbox).toBeDisabled();
	}
	await userEvent.click(
		second.getByRole("checkbox", { name: `選擇 ${sellerProducts[2].title}` }),
	);
	await expect.element(secondGroup()).toBePartiallyChecked();
	await expectAbsent(() =>
		canvas.queryByRole("button", { name: /移除.*已選/ }),
	);
	const selectedRow = within(
		required(
			second
				.getByRole("checkbox", { name: `選擇 ${sellerProducts[3].title}` })
				.closest("li"),
			"li",
		),
	);
	await userEvent.click(selectedRow.getByRole("button", { name: "移除" }));
	await expectAbsent(() =>
		second.queryByRole("checkbox", {
			name: `選擇 ${sellerProducts[3].title}`,
		}),
	);
	await expect
		.element(
			second.getByRole("checkbox", { name: `選擇 ${sellerProducts[2].title}` }),
		)
		.toBeInTheDocument();
	for (const item of sellerProducts.slice(0, 2))
		await expect
			.element(first.getByRole("checkbox", { name: `選擇 ${item.title}` }))
			.toBeInTheDocument();
	await expectTextContains(
		() => canvas.getByRole("status", { name: "購物車通知" }),
		`已移除 ${sellerProducts[3].title}`,
	);
	await userEvent.click(
		first.getByRole("checkbox", {
			name: `選取${firstSeller.sellerName}的全部商品`,
		}),
	);
	await expect
		.element(
			first.getByRole("checkbox", {
				name: `選取${firstSeller.sellerName}的全部商品`,
			}),
		)
		.toBeChecked();
	await expect
		.element(second.getByRole("button", { name: "改選本店商品" }))
		.toBeEnabled();
}

async function playAddress(container: HTMLElement) {
	const canvas = within(container);
	await userEvent.click(canvas.getByRole("button", { name: /收件地址/ }));
	const dialog = await findDialog("選擇收件地址");
	await expect.element(dialog).toBeVisible();
	const row = within(dialog).getByRole("button", { name: /預覽辦公室/ });
	row.focus();
	await expect.element(row).toHaveFocus();
	await userEvent.keyboard("{Enter}");
	await expectAbsent(() => screen.queryByRole("dialog"));
	await expectTextContains(
		() => canvas.getByRole("button", { name: /收件地址/ }),
		addresses[1].addressLines[0],
	);
	await userEvent.click(canvas.getByRole("button", { name: /收件地址/ }));
	await findDialog("選擇收件地址");
	await userEvent.keyboard("{Escape}");
	await expectAbsent(() => screen.queryByRole("dialog"));
}

async function playPageHeader(container: HTMLElement, onClear: () => void) {
	const canvas = within(container);
	const title = canvas.getByRole("heading", { name: "購物車", level: 1 });
	const clear = canvas.getByRole("button", { name: "清空購物車" });
	const titleBox = title.getBoundingClientRect();
	const clearBox = clear.getBoundingClientRect();
	expect(clearBox.left).toBeGreaterThanOrEqual(titleBox.right);
	expect(clearBox.top).toBeLessThan(titleBox.bottom);
	expect(clearBox.bottom).toBeGreaterThan(titleBox.top);
	expect(clearBox.height).toBeGreaterThanOrEqual(44);
	const header = required(container.querySelector("header"), "header");
	expect(header.scrollWidth).toBeLessThanOrEqual(header.clientWidth + 1);
	expect(header.querySelector("p")).toBeNull();
	await userEvent.click(clear);
	expect(onClear).toHaveBeenCalledOnce();
}

describe("Cart products", () => {
	it("caps quantity at the server maximum when stock is higher", async () => {
		const message = "伺服器提供的數量上限提示";
		const item = line({
			skuId: "server-max-seven",
			title: "伺服器上限商品",
			quantity: 6,
			availableQuantity: 50,
			maxQuantity: 7,
			maxQuantityMessage: create(LocalizedMessageSchema, {
				locale: "zh-TW",
				message,
			}),
		});
		const { container } = renderCart(<ProductRows items={[item]} />);
		const increment = screen.getByRole("button", {
			name: "增加 伺服器上限商品 數量",
		});
		await userEvent.click(increment);
		expect(
			(
				screen.getByRole("spinbutton", {
					name: "伺服器上限商品 數量",
				}) as HTMLInputElement
			).value,
		).toBe("7");
		expect((increment as HTMLButtonElement).disabled).toBe(true);
		await expectTextContains(() => container, message);
	});

	it("changes quantity and toggles selection by keyboard", async () => {
		const { container } = renderCart(<ProductRows />);
		await playProducts(container);
	});

	it("keeps the product row readable at 0.875x text", async () => {
		const { container } = renderCart(<ProductRows />, { textScale: 0.875 });
		await playProducts(container);
		await expectProductTextScale(container, 0.875);
	});

	it("keeps the product row readable at 1.125x text", async () => {
		const { container } = renderCart(<ProductRows />, { textScale: 1.125 });
		await playProducts(container);
		await expectProductTextScale(container, 1.125);
	});

	it("keeps quantity and selection working in the dark theme", async () => {
		const { container } = renderCart(<ProductRows />, { theme: "dark" });
		expect(document.documentElement.dataset.theme).toBe("dark");
		await playProducts(container);
	});

	it("applies the cart typography scale to headings, body and totals", async () => {
		const scale = 1;
		const { container } = renderCart(
			<section
				className="catalog-stack"
				style={{ maxWidth: 1000 }}
				aria-label="購物車字級層級"
			>
				<header>
					<h1 className="cart-type-page-title">購物車</h1>
					<p className="cart-type-body">確認選購商品，再選擇適合的配送方式。</p>
					<p className="cart-type-support">
						固定預覽資料；操作只會更新此畫面。
					</p>
				</header>
				<section aria-label="商品清單">
					<h2 className="cart-type-section-title">商品清單</h2>
					<ProductRows />
				</section>
				<div>
					<p className="cart-type-support">金額字級範例</p>
					<p className="cart-type-total">NT$ 1,840</p>
				</div>
			</section>,
			{ textScale: scale },
		);
		await expectProductTextScale(container, scale);
		const typography = [
			[".cart-type-page-title", 22, 28],
			[".cart-type-section-title", 22, 28],
			[".cart-type-body", 16, 24],
			[".cart-type-support", 14, 20],
			[".cart-type-total", 24, 32],
		] as const;
		for (const [selector, fontSize, lineHeight] of typography) {
			const element = required(
				container.querySelector<HTMLElement>(selector),
				selector,
			);
			await waitFor(() => {
				const style = getComputedStyle(element);
				expect(Number.parseFloat(style.fontSize)).toBeCloseTo(
					fontSize * scale,
					1,
				);
				expect(Number.parseFloat(style.lineHeight)).toBeCloseTo(
					lineHeight * scale,
					1,
				);
			});
		}
	});

	it("keeps long names and controls inside a 320px tile at 1.4x text", async () => {
		const { container } = renderCart(
			narrow(320, <ProductRows items={[...products, unavailable]} />),
			{ textScale: 1.4 },
		);
		await waitFor(() =>
			expect(
				document.documentElement.style.getPropertyValue("--hk-text-scale"),
			).toBe("1.4"),
		);
		expectQuantityBesidePhoto(container);
		for (const tile of container.querySelectorAll<HTMLElement>(".cart-tile")) {
			expect(tile.scrollWidth).toBeLessThanOrEqual(tile.clientWidth + 1);
			for (const control of tile.querySelectorAll<HTMLElement>(
				".cart-tile__qty, .cart-tile__total, .cart-tile__actions",
			)) {
				expect(control.getBoundingClientRect().right).toBeLessThanOrEqual(
					tile.getBoundingClientRect().right + 1,
				);
			}
		}
	});

	it("disables quantity for an unavailable item but still allows removing it", async () => {
		const { container } = renderCart(<ProductRows items={[unavailable]} />);
		const canvas = within(container);
		await expect.element(canvas.getByRole("spinbutton")).toBeDisabled();
		await expect
			.element(
				canvas.getByRole("button", { name: `增加 ${unavailable.title} 數量` }),
			)
			.toBeDisabled();
		await expect.element(canvas.getByRole("checkbox")).toBeEnabled();
		expect(canvas.queryByRole("button", { name: "稍後買" })).toBeNull();
		await userEvent.click(canvas.getByRole("button", { name: "移除" }));
		await expectAbsent(() => canvas.queryByRole("spinbutton"));
		await expectTextContains(
			() => canvas.getByRole("status", { name: "購物車通知" }),
			`已移除 ${unavailable.title}`,
		);
	});
});

describe("Cart seller selection", () => {
	beforeEach(() => {
		cleanups.push(guestSellerPreview());
	});

	it("switches seller scope and removes items one by one", async () => {
		const { container } = renderCart(<SellerSelectionPreview />);
		await playSellerSelection(container);
	});

	it("keeps quantity beside the photo on a 390px phone", async () => {
		const { container } = renderCart(narrow(390, <SellerSelectionPreview />));
		expectQuantityBesidePhoto(container);
		await playSellerSelection(container);
	});

	it("keeps seller controls inside the card at 320px and 1.4x text", async () => {
		const { container } = renderCart(narrow(320, <SellerSelectionPreview />), {
			textScale: 1.4,
		});
		expectQuantityBesidePhoto(container);
		await playSellerSelection(container);
		for (const group of container.querySelectorAll<HTMLElement>(
			".cart-page__seller-group",
		)) {
			expect(group.scrollWidth).toBeLessThanOrEqual(group.clientWidth + 1);
			for (const control of group.querySelectorAll<HTMLElement>(
				".cart-page__seller-switch, .cart-page__shop-link, .cart-page__seller-select",
			)) {
				await expectMinHeight(control, 43.99);
				expect(control.getBoundingClientRect().right).toBeLessThanOrEqual(
					group.getBoundingClientRect().right + 1,
				);
			}
		}
	});
});

describe("Cart address", () => {
	beforeEach(() => {
		cleanups.push(fixedPreviewDate());
	});

	it("selects a long address", async () => {
		const { container } = renderCart(
			<div style={{ maxWidth: 520 }}>
				<AddressPreview />
			</div>,
		);
		await playAddress(container);
	});

	it("keeps the address target unclipped at 320px and 1.4x text", async () => {
		const { container } = renderCart(narrow(320, <AddressPreview />), {
			textScale: 1.4,
		});
		await playAddress(container);
		for (const target of container.querySelectorAll<HTMLElement>("button")) {
			await expectMinHeight(target, 43.99);
			expect(target.scrollWidth).toBeLessThanOrEqual(target.clientWidth + 1);
		}
	});
});

describe("Cart coupon sheet", () => {
	it("selects an eligible coupon and disables one under its threshold", async () => {
		cleanups.push(fixedPreviewDate());
		const { container } = renderCart(<CouponPreview />);
		const canvas = within(container);
		await userEvent.click(
			canvas.getByRole("button", { name: "選擇預覽優惠券" }),
		);
		let dialog = await findDialog("選擇優惠券");
		const unavailableCoupon = within(dialog).getByRole("button", {
			name: /滿額門檻尚未達到/,
		});
		await expect.element(unavailableCoupon).toBeDisabled();
		await userEvent.click(
			within(dialog).getByRole("button", { name: /訂單折抵/ }),
		);
		await expectAbsent(() => screen.queryByRole("dialog"));
		await expectTextContains(
			() => canvas.getByRole("status", { name: "優惠券選擇" }),
			"已選擇：預覽優惠券・訂單折抵",
		);
		await userEvent.click(
			canvas.getByRole("button", { name: "選擇預覽優惠券" }),
		);
		dialog = await findDialog("選擇優惠券");
		await expect
			.element(within(dialog).getByRole("button", { name: /訂單折抵/ }))
			.toHaveAttribute("aria-pressed", "true");
		const clear = within(dialog).getByRole("button", { name: "不使用優惠券" });
		expect(Number.parseFloat(getComputedStyle(clear).fontSize)).toBeCloseTo(
			16,
			1,
		);
		await expectMinHeight(clear, 43.99);
	});
});

describe("CartPageHeader", () => {
	it("puts the title and the clear action on one row", async () => {
		const onClear = vi.fn();
		const { container } = renderCart(<CartPageHeader onClear={onClear} />);
		await playPageHeader(container, onClear);
	});

	it("keeps the title and the clear action on one row at 320px and 1.4x text", async () => {
		const onClear = vi.fn();
		const { container } = renderCart(
			narrow(320, <CartPageHeader onClear={onClear} />),
			{ textScale: 1.4 },
		);
		await playPageHeader(container, onClear);
	});
});

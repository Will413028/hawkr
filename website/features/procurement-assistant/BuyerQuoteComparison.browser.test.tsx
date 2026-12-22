import { describe, expect, it, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { ViewTransitions } from "@/components/shared/view-transitions";
import { renderWithIntl } from "@/tests/browser/render";
import BuyerQuoteComparison from "./BuyerQuoteComparison";
import type { BuyerFacingSellerResponse } from "./buyer-quote-contract";

vi.mock("@/lib/intl/use-router", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/lib/intl/use-router")>();
	const { staticRouter } = await import("@/tests/browser/static-router");
	return { ...actual, useRouter: () => staticRouter };
});

function response(
	overrides: Partial<BuyerFacingSellerResponse> = {},
	quoteOverrides: Partial<BuyerFacingSellerResponse["quote"]> = {},
): BuyerFacingSellerResponse {
	return {
		sellerResponseId: "1234567890123456788",
		sellerResponseVersion: "1234567890123456791",
		status: "SUBMITTED",
		payloadHash: "a".repeat(64),
		submittedAt: "2026-09-13T02:00:00Z",
		seller: {
			displayName: "範例鮮果合作社",
			partyType: "PLATFORM_SELLER",
			storeCode: "greenfield",
		},
		quote: {
			responseType: "MANUAL_QUOTE",
			specNote: "出貨前抽驗三箱",
			unitBasis: { quantity: "1", unit: "KG" },
			offeredQuantity: "500",
			offeredQuantityUnit: "KG",
			conversionBasis: "",
			currency: "TWD",
			goodsAmount: "18000",
			shippingAmount: "0",
			taxAmount: "900",
			taxInclusionBasis: "TAX_EXCLUDED",
			totalAmount: "18900",
			handlingDays: "3",
			promisedDeliveryAt: "2026-09-20T02:00:00Z",
			validUntil: "2026-09-18T02:00:00Z",
			termsNote: "需自備棧板",
			deviationDisclosure: "",
			...quoteOverrides,
		},
		outsideBuyerRequestedRange: false,
		shortlisted: false,
		acceptability: "ACCEPTABLE",
		...overrides,
	};
}

const externalVendorCatty = response(
	{
		sellerResponseId: "1234567890123456789",
		sellerResponseVersion: "1234567890123456792",
		submittedAt: "2026-09-13T04:30:00Z",
		seller: {
			displayName: "豐田產地直送",
			partyType: "EXTERNAL_VENDOR",
			storeCode: "",
		},
		outsideBuyerRequestedRange: true,
	},
	{
		unitBasis: { quantity: "1", unit: "CATTY" },
		offeredQuantityUnit: "CATTY",
		conversionBasis: "1 台斤 = 0.6 公斤",
		goodsAmount: "12600",
		shippingAmount: "800",
		taxAmount: "0",
		taxInclusionBasis: "TAX_INCLUDED",
		totalAmount: "13400",
		handlingDays: "5",
		deviationDisclosure: "採收量受天候影響，可能短交一成",
	},
);

const supersededVersion = response({
	sellerResponseId: "1234567890123456790",
	sellerResponseVersion: "1234567890123456793",
	submittedAt: "2026-09-12T09:00:00Z",
	seller: {
		displayName: "山城果園",
		partyType: "PLATFORM_SELLER",
		storeCode: "mountain",
	},
	acceptability: "SUPERSEDED",
});

type Props = React.ComponentProps<typeof BuyerQuoteComparison>;

function setup(overrides: Partial<Props> = {}) {
	const props: Props = {
		responses: [response(), externalVendorCatty, supersededVersion],
		onToggleShortlist: vi.fn(async (_target, shortlisted: boolean) => ({
			ok: true as const,
			data: shortlisted,
		})),
		...overrides,
	};
	const view = renderWithIntl(
		<ViewTransitions>
			<div style={{ width: "100%", maxWidth: 1100, padding: 16 }}>
				<BuyerQuoteComparison {...props} />
			</div>
		</ViewTransitions>,
	);
	return { ...view, props };
}

describe("BuyerQuoteComparison", () => {
	it("compares three quotes and keeps the superseded one unacceptable", async () => {
		setup();
		await expect
			.element(page.getByText("收到 3 份正式回價", { exact: true }))
			.toBeVisible();
		await expect
			.element(
				page.getByText("各家的計價基準不同，單價不可直接相比", { exact: true }),
			)
			.toBeVisible();
		await expect
			.element(page.getByText("已被新版本取代", { exact: true }))
			.toBeVisible();
		await expect.element(page.getByText(/37\.8/)).not.toBeInTheDocument();
	});

	it("shows the version detail", async () => {
		setup({ responses: [externalVendorCatty] });
		await userEvent.click(
			page.getByRole("button", { name: "查看明細", exact: true }),
		);
		await expect
			.element(page.getByText("換算依據", { exact: true }))
			.toBeVisible();
		await expect
			.element(page.getByText("1 台斤 = 0.6 公斤", { exact: true }))
			.toBeVisible();
		await expect
			.element(
				page.getByText("採收量受天候影響，可能短交一成", { exact: true }),
			)
			.toBeVisible();
		await expect
			.element(page.getByText("超出你的希望詢價區間", { exact: true }))
			.toBeVisible();
	});

	it("says no quote has arrived yet", async () => {
		setup({ responses: [] });
		await expect
			.element(page.getByText("收到 0 份正式回價", { exact: true }))
			.toBeVisible();
		await expect
			.element(page.getByText(/已發布不代表賣家已經看到或已經報價/))
			.toBeVisible();
	});
});

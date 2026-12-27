// @vitest-environment jsdom

import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { commonPolicyCategory } from "@hawkr/ui-text/keys";
import { cleanup, render, screen } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Identity } from "@/lib/auth/storage";

const mocks = vi.hoisted(() => ({
	auth: { status: "unknown", identity: null } as {
		status: string;
		identity: unknown;
	},
}));
vi.mock("@/lib/auth/context", () => ({ useAuth: () => mocks.auth }));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		href,
		children,
		className,
	}: {
		href: string;
		children: React.ReactNode;
		className?: string;
	}) => React.createElement("a", { href, className }, children),
}));

import { optionalText, uiTextFor } from "@/lib/i18n/ui-text";
import { messagesFor } from "@/lib/intl/config";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import AccountSuspensionBanner from "./AccountSuspensionBanner";

const ut = uiTextFor("zh-TW");
const CATEGORY_TEXT = optionalText(
	ut,
	commonPolicyCategory(PolicyCategory.HARASSMENT),
) as string;

function identity(
	suspension?: Identity["suspension"],
	restriction?: Identity["restriction"],
): Identity {
	return {
		accountId: "7",
		isSeller: false,
		...(suspension ? { suspension } : {}),
		...(restriction ? { restriction } : {}),
	};
}
function show(auth: { status: string; identity: unknown }) {
	mocks.auth = auth;
	return render(React.createElement(AccountSuspensionBanner), {
		wrapper: IntlTestWrapper,
	});
}

afterEach(() => {
	cleanup();
	mocks.auth = { status: "unknown", identity: null };
});

describe("AccountSuspensionBanner", () => {
	it("a suspended signed-in account sees the banner with category, reason and the enforcement link", () => {
		show({
			status: "signedIn",
			identity: identity({
				category: PolicyCategory.HARASSMENT,
				reason: "repeated abuse",
			}),
		});
		expect(CATEGORY_TEXT).toBeTruthy();
		const banner = screen.getByRole("status");
		expect(banner.textContent).toContain("帳號已停權，部分功能受限");
		expect(banner.textContent).toContain(CATEGORY_TEXT);
		expect(banner.textContent).toContain("repeated abuse");
		expect(
			screen.getByRole("link", { name: "查看詳情" }).getAttribute("href"),
		).toBe("/account/enforcements");
	});

	it("a restricted account sees the same kind of banner with the enforcement link", () => {
		show({
			status: "signedIn",
			identity: identity(undefined, {
				category: PolicyCategory.HARASSMENT,
				reason: "spamming",
			}),
		});
		const banner = screen.getByRole("status");
		expect(banner.textContent).toContain("買家功能受限");
		expect(banner.textContent).toContain(CATEGORY_TEXT);
		expect(banner.textContent).toContain("spamming");
		expect(
			screen.getByRole("link", { name: "查看詳情" }).getAttribute("href"),
		).toBe("/account/enforcements");
	});

	it("shows nothing for a signed-in account without suspension or restriction", () => {
		show({ status: "signedIn", identity: identity() });
		expect(screen.queryByRole("status")).toBeNull();
	});

	it.each(["guest", "unknown", "unavailable"])(
		"shows nothing while %s",
		(status) => {
			show({ status, identity: null });
			expect(screen.queryByRole("status")).toBeNull();
		},
	);

	it("UNSPECIFIED category and an empty reason add no text", () => {
		show({
			status: "signedIn",
			identity: identity({
				category: PolicyCategory.UNSPECIFIED,
				reason: "",
			}),
		});
		const banner = screen.getByRole("status");
		expect(banner.querySelectorAll("span")).toHaveLength(1);
		expect(banner.textContent).toBe("帳號已停權，部分功能受限查看詳情");
	});

	it("shows the English wording under the en locale", () => {
		mocks.auth = {
			status: "signedIn",
			identity: identity({ category: PolicyCategory.UNSPECIFIED, reason: "" }),
		};
		render(React.createElement(AccountSuspensionBanner), {
			wrapper: ({ children }: { children: React.ReactNode }) =>
				React.createElement(NextIntlClientProvider, {
					locale: "en",
					messages: messagesFor("en"),
					children,
				}),
		});
		expect(screen.getByRole("status").textContent).toBe(
			"Your account is suspended; some features are limitedView details",
		);
	});
});

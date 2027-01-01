"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import {
	type Account,
	IdentityAdminService,
} from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { identityRole } from "@hawkr/ui-text/keys";
import { useQueries, useQuery } from "@tanstack/react-query";
import { AdminError, errorMessage } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import type { Choice, SearchResults, SearchSource } from "./types";

const ACCOUNT_PAGE_SIZE = 100;
const ACCOUNT_MAX_PAGES = 10;

export function accountChoice(account: Account): Choice {
	const roles = [
		"買家",
		...account.roles.map((role) => staffTextOrUnknown(identityRole(role))),
	];
	const created = account.createTime
		? formatDateTimeShort(timestampDate(account.createTime))
		: "—";
	return {
		id: account.id,
		name: account.email || "沒有 Email",
		detail: `建立 ${created}・角色 ${roles.join("、")}`,
	};
}

function useIdentityClient() {
	return createClient(IdentityAdminService, useTransport());
}

type IdentityClient = ReturnType<typeof useIdentityClient>;

async function accountsByEmail(client: IdentityClient, email: string) {
	const accounts: Account[] = [];
	let pageToken = "";
	for (let page = 0; page < ACCOUNT_MAX_PAGES; page++) {
		const res = await client.listAccounts({
			email,
			pageSize: ACCOUNT_PAGE_SIZE,
			pageToken,
		});
		accounts.push(...res.accounts);
		if (!res.nextPageToken) return accounts;
		pageToken = res.nextPageToken;
	}
	throw new AdminError("account.tooManyPages", {
		email,
		pages: ACCOUNT_MAX_PAGES,
	});
}

async function accountsById(client: IdentityClient, accountId: string) {
	try {
		const res = await client.getAccount({ accountId });
		return res.account ? [res.account] : [];
	} catch (error) {
		const code = ConnectError.from(error).code;
		if (code === Code.NotFound || code === Code.InvalidArgument) return [];
		throw error;
	}
}

function useAccountResults(keyword: string | null): SearchResults {
	const client = useIdentityClient();
	const query = useQuery({
		queryKey: ["search-select", "accounts", keyword],
		enabled: Boolean(keyword),
		queryFn: () =>
			keyword?.includes("@")
				? accountsByEmail(client, keyword)
				: accountsById(client, keyword ?? ""),
	});
	return {
		choices: (query.data ?? []).map(accountChoice),
		loading: query.isLoading,
		error: query.error ? errorMessage(query.error) : "",
		retry: () => void query.refetch(),
		truncated: false,
	};
}

function useAccountDetails(ids: readonly string[]) {
	const client = useIdentityClient();
	const queries = useQueries({
		queries: ids.map((id) => ({
			queryKey: ["search-select", "account", id],
			queryFn: () => accountsById(client, id),
		})),
	});
	return new Map(
		queries.flatMap((query) =>
			(query.data ?? []).map(
				(account) => [account.id, accountChoice(account)] as const,
			),
		),
	);
}

export const accountSource: SearchSource = {
	placeholder: "完整 Email 或帳號 ID",
	searchOnEmpty: false,
	useResults: useAccountResults,
	useDetails: useAccountDetails,
	usePick: () => async (choice) => choice,
};

const noDetails: ReadonlyMap<string, Choice> = new Map();

export const buyerSource: SearchSource = {
	...accountSource,
	useDetails: () => noDetails,
	usePick: function usePickBuyer() {
		const client = useIdentityClient();
		return async (choice) => {
			const res = await client.getAccount({ accountId: choice.id });
			if (!res.buyerId) throw new AdminError("account.noBuyer");
			return {
				id: res.buyerId,
				name: choice.name,
				detail: `帳號 ID ${choice.id}・${choice.detail}`,
			};
		};
	},
};

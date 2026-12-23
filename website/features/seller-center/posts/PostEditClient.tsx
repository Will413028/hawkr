"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { BackLink } from "@/components/shared/BackLink";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { ApiClientError } from "@/lib/api/client";
import type { MyPostDetail } from "@/lib/api/openapi-types";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import PostComposeClient from "./PostComposeClient";

function isNotFound(error: unknown): boolean {
	if (error instanceof ConnectError) return error.code === Code.NotFound;
	return (
		error instanceof ApiClientError &&
		(error.status === 404 || error.code === 404)
	);
}

export default function PostEditClient({ id }: { id: string }) {
	const t = useTranslations("seller.postComposer");
	const scope = useSellerDataScope();
	const posts = scope.repos.posts;
	const [detail, setDetail] = React.useState<MyPostDetail | null>(null);
	const [loading, setLoading] = React.useState(true);
	const [failure, setFailure] = React.useState<
		"notFound" | "loadFailed" | null
	>(null);

	React.useEffect(() => {
		let cancelled = false;
		(async () => {
			try {
				const d = await posts.fetchSellerPostDetail(id);
				if (cancelled) return;
				setDetail(d);
			} catch (e) {
				if (cancelled) return;
				setFailure(isNotFound(e) ? "notFound" : "loadFailed");
			} finally {
				if (!cancelled) setLoading(false);
			}
		})();
		return () => {
			cancelled = true;
		};
	}, [id, posts]);

	if (loading) {
		return (
			<div className="post-compose">
				<SellerPageShell title={t("editTitle")}>
					<p className="post-compose__hint">{t("loading")}</p>
				</SellerPageShell>
			</div>
		);
	}

	if (failure || !detail) {
		return (
			<div className="post-compose">
				<BackLink
					fallbackHref={
						scope.workspaceBase
							? `${scope.workspaceBase}/posts`
							: "/seller-center/posts"
					}
					className="post-compose__back"
				>
					<AppIcon name="arrow-left" size={16} />
					{t("back")}
				</BackLink>
				<SellerPageShell title={t("editTitle")}>
					<p className="post-compose__error" role="alert">
						{t(failure ?? "notFound")}
					</p>
				</SellerPageShell>
			</div>
		);
	}

	const linkedProductId = detail.products[0]?.id;

	return (
		<PostComposeClient
			edit={{
				id: detail.id,
				content: detail.content,
				imageKey: detail.imageKeys[0],
				etag: detail.etag,
				publishStatus: detail.publishStatus,
				scheduledPublishAt: detail.scheduledPublishAt,
				productId:
					linkedProductId != null ? String(linkedProductId) : undefined,
			}}
		/>
	);
}

"use client";

import type { MessageInitShape } from "@bufbuild/protobuf";
import type { CreateMeasureRequestSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type { AdminPost } from "@hawkr/api/gen/hawkr/admin/social/v1alpha1/social_pb";
import { StoreReference } from "@/components/reference/Reference";
import ContentTakedownFormDialog from "./ContentTakedownFormDialog";
import { postTakedownKind } from "./post-actions";

interface Props {
	post: AdminPost;
	onClose: () => void;
	onConfirm: (
		request: MessageInitShape<typeof CreateMeasureRequestSchema>,
	) => Promise<void>;
}

export default function ContentTakedownDialog({
	post,
	onClose,
	onConfirm,
}: Props) {
	return (
		<ContentTakedownFormDialog
			target={post}
			kind={postTakedownKind()}
			title="下架貼文"
			description={
				<>
					貼文 {post.id}（店家 <StoreReference id={post.storeId} href={null} />
					）會以內容下架措施下架，不再公開。
				</>
			}
			failureMessage="下架失敗，貼文狀態沒有變動；請確認網路狀態後再試一次。"
			onClose={onClose}
			onConfirm={onConfirm}
		/>
	);
}

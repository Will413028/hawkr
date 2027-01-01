import type { ReviewQueueItem } from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import {
	AccountReference,
	StoreReference,
} from "@/components/reference/Reference";

export function QueueStore({ item }: { item: ReviewQueueItem }) {
	if (item.storeId)
		return <StoreReference id={item.storeId} name={item.storeName} />;
	if (item.storeName) return item.storeName;
	const subject = item.subject;
	if (subject.case === "authorityTarget" && subject.value.accountId)
		return (
			<>
				帳號 <AccountReference id={subject.value.accountId} />
			</>
		);
	return "-";
}

"use client";

import { use } from "react";
import CollectionEditor from "../CollectionEditor";

export default function EditCollectionPage({
	params,
}: {
	params: Promise<{ id: string }>;
}) {
	const { id } = use(params);
	return <CollectionEditor collectionId={id} />;
}

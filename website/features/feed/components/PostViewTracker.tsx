"use client";

import { useEffect } from "react";
import { recordPostView } from "@/lib/posts/repo";

export default function PostViewTracker({ postId }: { postId: string }) {
	useEffect(() => {
		void recordPostView(postId);
	}, [postId]);
	return null;
}

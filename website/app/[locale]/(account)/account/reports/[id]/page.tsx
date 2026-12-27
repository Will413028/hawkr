import ReportDetailClient from "@/features/account/screens/reports/ReportDetailClient";

export const metadata = { title: "檢舉詳情" };

export default async function Page({
	params,
}: {
	params: Promise<{ id: string }>;
}) {
	const { id } = await params;
	return <ReportDetailClient reportId={id} />;
}

import localFont from "next/font/local";

export const zenMaruGothic = localFont({
	src: [
		{
			path: "./files/zen-maru-gothic-latin-400.woff2",
			weight: "400",
			style: "normal",
		},
		{
			path: "./files/zen-maru-gothic-latin-500.woff2",
			weight: "500",
			style: "normal",
		},
		{
			path: "./files/zen-maru-gothic-latin-700.woff2",
			weight: "700",
			style: "normal",
		},
		{
			path: "./files/zen-maru-gothic-latin-900.woff2",
			weight: "900",
			style: "normal",
		},
	],
	variable: "--font-zen-maru",
	display: "optional",
	preload: false,
});

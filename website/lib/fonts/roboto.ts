import localFont from "next/font/local";

export const roboto = localFont({
	src: "./files/roboto-latin.woff2",
	weight: "100 900",
	style: "normal",
	variable: "--font-roboto",
	display: "optional",

	preload: false,
});

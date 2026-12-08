import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import Avatar from "../components/shared/Avatar";

const avatarSource = () =>
	readFile(new URL("../components/shared/Avatar.tsx", import.meta.url), "utf8");

test("a pending avatar renders the image, not the fallback element", () => {
	const markup = renderToStaticMarkup(
		createElement(Avatar, {
			src: "public/avatar/buyer-1.png",
			name: "陳小美",
			alt: "陳小美",
			entity: "buyer",
			className: "size-10 rounded-full object-cover",
		}),
	);

	assert.match(markup, /<img/, `expected an <img>, got: ${markup}`);
	assert.doesNotMatch(
		markup,
		/<span/,
		"the fallback element must not stand in for a src that is merely loading",
	);
	assert.doesNotMatch(markup, /role="img"/);
	assert.doesNotMatch(markup, />陳</);
});

test("the placeholder fallback is painted under the image, not in its place", () => {
	const markup = renderToStaticMarkup(
		createElement(Avatar, {
			src: "public/avatar/buyer-2.png",
			entity: "buyer",
			className: "size-10 rounded-full object-cover",
		}),
	);

	assert.match(markup, /<img/);
	assert.match(
		markup,
		/background-image:url\(\/placeholders\/avatar\.svg\)/,
		`placeholder layer missing from: ${markup}`,
	);
	assert.match(markup, /background-size:cover/);
	assert.doesNotMatch(markup, /<span|<div/);
});

test("a seller avatar keeps its className on the image element", () => {
	const markup = renderToStaticMarkup(
		createElement(Avatar, {
			src: "public/avatar/seller-1.png",
			name: "陳記",
			entity: "seller",
			className: "seller-hero__avatar-img",
			fallbackClassName: "seller-hero__avatar--fallback",
		}),
	);

	assert.match(markup, /class="seller-hero__avatar-img"/);
	assert.doesNotMatch(markup, /seller-hero__avatar--fallback/);
});

test("no timer may treat a slow avatar as a broken one", async () => {
	const source = await avatarSource();

	assert.doesNotMatch(
		source,
		/setTimeout/,
		"Avatar must not schedule anything: a timeout cannot tell a slow image from a broken one, and acting on one destroys the other (#410)",
	);
	assert.doesNotMatch(source, /clearTimeout|stallTimer/);
});

test("the hydration-race guard survives", async () => {
	const source = await avatarSource();

	assert.match(source, /\.complete/);
	assert.match(source, /naturalWidth === 0/);
	assert.match(source, /onError/);
});

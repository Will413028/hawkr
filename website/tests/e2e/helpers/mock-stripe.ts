import type { Page } from "@playwright/test";

declare global {
	interface Window {
		__stripeConfirmCalls?: Array<{ return_url?: string; redirect?: string }>;
	}
}

export async function installStripeStub(page: Page): Promise<void> {
	await page.route("https://js.stripe.com/**", (route) =>
		route.fulfill({
			status: 200,
			contentType: "application/javascript",
			body: `
(function () {
  window.__stripeConfirmCalls = [];
  function element() {
    var handlers = {};
    return {
      mount: function (node) {
        var host = typeof node === "string" ? document.querySelector(node) : node;
        if (host) {
          // 真的 Payment Element 在容器裡插入 iframe；空的容器沒有高度，Playwright 視為不可見。
          var frame = document.createElement("div");
          frame.style.height = "40px";
          host.appendChild(frame);
          host.setAttribute("data-testid", "stub-payment-element");
        }
        (handlers.ready || []).forEach(function (h) { h(); });
      },
      on: function (name, h) { (handlers[name] = handlers[name] || []).push(h); },
      update: function () {},
      unmount: function () {},
      destroy: function () {},
      collapse: function () {}
    };
  }
  window.Stripe = function () {
    return {
      registerAppInfo: function () {},
      _registerWrapper: function () {},
      createToken: function () { return Promise.resolve({}); },
      createPaymentMethod: function () { return Promise.resolve({}); },
      confirmCardPayment: function () { return Promise.resolve({}); },
      elements: function () {
        return {
          create: element,
          getElement: function () { return null; },
          update: function () {},
          fetchUpdates: function () { return Promise.resolve({}); },
          submit: function () { return Promise.resolve({}); }
        };
      },
      confirmPayment: function (args) {
        window.__stripeConfirmCalls.push(args.confirmParams);
        return Promise.resolve({});
      }
    };
  };
})();
`,
		}),
	);
}

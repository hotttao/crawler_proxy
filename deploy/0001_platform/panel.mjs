import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";

const { chromium } = createRequire(
	new URL("../../ui_crawler/package.json", import.meta.url),
)("playwright");
const { web, identity, users } = JSON.parse(readFileSync(0, "utf8"));
const browser = await chromium.launch();
try {
	const context = await browser.newContext({
		locale: "zh-CN",
		viewport: { width: 1400, height: 910 },
	});
	const page = await context.newPage();
	page.setDefaultTimeout(8000);
	const loaded = [];
	const errors = [];
	page.on("pageerror", (error) => errors.push(error.name));
	page.on("request", (req) => {
		if (req.url().includes("/bundle.js")) loaded.push(req.url());
	});
	await page.route("**/*", async (route) => {
		const url = new URL(route.request().url());
		if (url.origin !== web) return route.abort();
		if (
			url.pathname.startsWith("/api/auth/") ||
			url.pathname.startsWith("/api/users/")
		) {
			const response = await route.fetch({
				url: identity + url.pathname + url.search,
			});
			return route.fulfill({ response });
		}
		if (url.pathname.startsWith("/api/") || url.pathname.startsWith("/_"))
			return route.continue();
		const path = url.pathname.startsWith("/assets/")
			? url.pathname.slice(1)
			: "index.html";
		return route.fulfill({ path: join("web/dist", path) });
	});
	const login = (value) =>
		context.addCookies([{ name: "token", value, url: web, httpOnly: true }]);
	const button = (name) => page.getByRole("button", { name }).first();
	await login(users.a);
	const ready = [
		"/api/plugins",
		"/api/mcp-catalog",
		"/api/workspaces/w/config",
	].map((path) =>
		page.waitForResponse((r) => r.url() === web + path && r.status() === 200),
	);
	await page.goto(web + "/w/w");
	await Promise.all(ready);
	await button(/打开应用|Open app/).click();
	await page.locator("[cmdk-list]").waitFor();
	const item = page.getByText("Media Crawler", { exact: true }).first();
	await item.waitFor();
	assert.deepEqual(loaded, []);
	await item.click();
	await button(/查看详情|View details/).click();
	await page
		.getByText(/sample-a/)
		.first()
		.waitFor();
	assert.equal(loaded.length, 1);
	assert.ok(
		loaded[0].startsWith(web + "/api/plugins/media-crawler-web/bundle.js?v="),
	);
	await login(users.b);
	await page.evaluate(() => window.dispatchEvent(new Event("focus")));
	await button(/查看详情|View details/).click();
	await page
		.getByText(/sample-b/)
		.first()
		.waitFor();
	assert.equal(await page.getByText(/sample-a/).count(), 0);
	await button(/采集能力|Capabilities/).click();
	await page
		.getByText(/暂未开放采集|Collection is unavailable/)
		.first()
		.waitFor();
	assert.deepEqual(errors, []);
	console.log(
		"PASS Infra Web lazy panel, shared workspace user switch, task details, results and capabilities",
	);
} finally {
	await browser.close();
}

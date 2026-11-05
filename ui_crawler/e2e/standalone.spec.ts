import { expect, test } from "@playwright/test";

// UI contract tests use explicit fixtures. They do not claim crawler execution.
test("unauthorized identity prevents business requests and exposes no token input", async ({
  page,
}) => {
  let businessRequests = 0;
  await page.route("**/api/auth/me", (route) =>
    route.fulfill({ status: 401, json: {} }),
  );
  await page.route("**/crawler-api/**", (route) => {
    businessRequests++;
    return route.fulfill({ status: 500 });
  });
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "连接你的 media_agent 账号" }),
  ).toBeVisible();
  await expect(page.locator("input[type=password]")).toHaveCount(0);
  expect(businessRequests).toBe(0);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});

test("unimplemented backend is an explicit error, never an empty list or fake success", async ({
  page,
}) => {
  await page.route("**/api/auth/me", (route) =>
    route.fulfill({ json: { id: "fixture-owner", username: "Fixture" } }),
  );
  await page.route("**/crawler-api/v1/jobs?*", (route) =>
    route.fulfill({ status: 404, json: {} }),
  );
  await page.goto("/jobs");
  await expect(page.getByRole("alert")).toContainText("任务接口尚未接入");
  await expect(page.getByText("还没有抓取任务")).toHaveCount(0);
});

test("task submit, cancel and results use the contract API without browser Bearer", async ({
  page,
}) => {
  const job = {
    id: "fixture-job",
    platform: "dy",
    operation: "detail",
    status: "running",
    created_at: "2026-11-03T10:00:00Z",
  };
  let submitted: unknown;
  await page.route("**/api/auth/me", (route) =>
    route.fulfill({ json: { id: "fixture-owner", username: "Fixture" } }),
  );
  await page.route("**/crawler-api/**", async (route) => {
    const req = route.request();
    expect(req.headers().authorization).toBeUndefined();
    const path = new URL(req.url()).pathname;
    if (path.endsWith("/credentials"))
      return route.fulfill({
        json: {
          items: [
            {
              id: "fixture-credential",
              platform: "dy",
              status: "active",
              browser_id: "fixture-browser",
            },
          ],
        },
      });
    if (path.endsWith("/cancel")) {
      job.status = "cancelled";
      return route.fulfill({ json: { status: job.status } });
    }
    if (path.endsWith("/results"))
      return route.fulfill({
        json: {
          items: [
            {
              kind: "video",
              payload_json: JSON.stringify({
                title: "Fixture video",
                price: 12.5,
              }),
            },
          ],
          total: 1,
        },
      });
    if (req.method() === "POST") {
      submitted = req.postDataJSON();
      return route.fulfill({
        status: 202,
        json: { job_id: job.id, status: "queued" },
      });
    }
    return route.fulfill({ json: { items: [job], total: 1 } });
  });
  await page.goto("/jobs/new");
  await page
    .getByLabel("内容链接 / ID")
    .fill("https://www.douyin.com/video/123");
  await page.getByLabel("平台凭据").selectOption("fixture-credential");
  await page.getByRole("button", { name: "提交任务" }).click();
  await expect(page.getByText("抓取中", { exact: true })).toBeVisible();
  expect(submitted).toEqual({
    platform: "dy",
    operation: "detail",
    credential_id: "fixture-credential",
    params: {
      urls: ["https://www.douyin.com/video/123"],
      max_items: 20,
      comments: false,
    },
  });
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("button", { name: "取消任务" }).click();
  await expect(page.getByText("已取消", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "查看结果" }).click();
  await expect(page.locator("pre")).toContainText("Fixture video");
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});

test("product results show category, image, cart identity and an unconverted zero price", async ({
  page,
}) => {
  await page.route("**/api/auth/me", (route) =>
    route.fulfill({ json: { id: "fixture-owner", username: "Fixture" } }),
  );
  await page.route("**/crawler-api/**", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            kind: "douyin_products",
            payload_json: JSON.stringify({
              aweme_id: "fixture-video",
              has_product: true,
              observed_at: "2026-11-05T00:00:00Z",
              products: [
                {
                  product_id: "product-one",
                  promotion_id: "cart-one",
                  title: "测试电池",
                  elastic_title: "电池",
                  image_uri: "image-key",
                  image_urls: ["https://example.com/product.png"],
                  category: {
                    FirstCName: "3C数码",
                    SecondCName: "配件",
                    ThirdCName: "干电池",
                    FourthCName: "",
                  },
                  price_raw: 0,
                  price_unit: null,
                },
              ],
            }),
          },
        ],
        total: 1,
      },
    }),
  );
  await page.goto("/results?job_id=fixture");
  await expect(page.getByRole("heading", { name: "挂车商品" })).toBeVisible();
  await expect(
    page.getByText("3C数码 / 配件 / 干电池", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText("cart-one", { exact: true })).toBeVisible();
  await expect(page.getByRole("img", { name: "测试电池" })).toHaveAttribute(
    "src",
    "https://example.com/product.png",
  );
  await expect(
    page.locator("dd").filter({ hasText: "平台未提供价格单位" }),
  ).toContainText("0");
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});

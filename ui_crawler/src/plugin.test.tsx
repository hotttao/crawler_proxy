import {
  act,
  fireEvent,
  render,
  waitFor,
  within,
} from "@testing-library/react";
import type { ComponentType } from "react";
import { afterEach, beforeAll, expect, it, vi } from "vitest";

let Panel: ComponentType<{ workspaceId: string; instanceId: string }>;
beforeAll(async () => {
  window.tos = {
    registerPanel: ({ component }) => {
      Panel = component;
    },
  };
  document.documentElement.lang = "zh-CN";
  await import("./plugin");
});
afterEach(() => vi.unstubAllGlobals());

const user = {
  id: "viewer-a",
  workspace_id: "w",
  operations: [
    "session.read",
    "list_crawl_jobs",
    "get_crawl_jobs",
    "list_crawl_results",
    "list_crawl_capabilities",
  ],
};
const job = {
  job_id: "11111111-1111-4111-8111-111111111111",
  platform: "dy",
  operation: "detail",
  status: "failed",
  partial: true,
  created_at: "2026-12-29T10:00:00Z",
  finished_at: "2026-12-29T10:04:00Z",
  error_code: "test_error",
};

function mount() {
  const view = render(<Panel workspaceId="w" instanceId="instance" />);
  const root = view.container.firstElementChild?.shadowRoot;
  if (!root) throw new Error("no shadow root");
  return { ...view, screen: within(root as unknown as HTMLElement) };
}

it("uses only the same-origin viewer session, server filtering and returned offsets", async () => {
  const commands: { operation: string; arguments: Record<string, unknown> }[] =
    [];
  const api = vi.fn(async (url: string, options: RequestInit) => {
    if (url === "/_saas/media-crawler/me") return Response.json(user);
    const cmd = JSON.parse(String(options.body));
    commands.push(cmd);
    let data: unknown;
    switch (cmd.operation) {
      case "list_crawl_jobs":
        data = { items: [job], total: 1 };
        break;
      case "get_crawl_jobs":
        data = { items: [{ index: 0, data: job }] };
        break;
      case "list_crawl_results":
        data = {
          status: "failed",
          partial: true,
          total: 3,
          ...(cmd.arguments.offset
            ? {
                items: [
                  {
                    item_index: 1,
                    kind: "douyin_products",
                    fields: { has_product: "false" },
                  },
                  {
                    item_index: 2,
                    kind: "douyin_products",
                    fields: { has_product: "true" },
                  },
                ],
              }
            : {
                next_offset: 1,
                items: [
                  {
                    item_index: 0,
                    kind: "douyin_products",
                    fields: { secret: "private" },
                  },
                ],
              }),
        };
        break;
      case "list_crawl_capabilities":
        data = { items: [], ready: false };
        break;
    }
    return Response.json({ data });
  });
  vi.stubGlobal("fetch", api);
  const { screen } = mount();
  await screen.findByText("11111111");
  fireEvent.change(screen.getByLabelText("按状态筛选"), {
    target: { value: "failed" },
  });
  fireEvent.click(await screen.findByText("查看详情"));
  await screen.findByText("商品情况未知");
  expect(screen.queryByText("private")).toBeNull();
  expect(screen.getByText("test_error")).toBeTruthy();
  fireEvent.click(screen.getByLabelText("下一页"));
  await screen.findByText("未发现商品");
  expect(screen.getByText("发现商品")).toBeTruthy();
  fireEvent.click(screen.getByLabelText("上一页"));
  await screen.findByText("商品情况未知");
  fireEvent.click(screen.getByText("采集能力"));
  await screen.findByText("暂未开放采集");
  expect(commands.slice(0, 3)).toEqual([
    { operation: "list_crawl_jobs", arguments: { offset: 0, limit: 10 } },
    {
      operation: "list_crawl_jobs",
      arguments: { offset: 0, limit: 10, status: "failed" },
    },
    { operation: "get_crawl_jobs", arguments: { job_ids: [job.job_id] } },
  ]);
  expect(
    commands
      .filter((c) => c.operation === "list_crawl_results")
      .map((c) => c.arguments.offset),
  ).toEqual([0, 1, 0]);
  for (const [url, options] of api.mock.calls) {
    expect(url).toBe(
      options.method === "GET"
        ? "/_saas/media-crawler/me"
        : "/_saas/media-crawler/catalog",
    );
    expect(options.credentials).toBe("same-origin");
    expect(options.cache).toBe("no-store");
    expect(options.headers).toEqual(
      options.method === "GET"
        ? { "X-Workspace-ID": "w" }
        : { "X-Workspace-ID": "w", "Content-Type": "application/json" },
    );
  }
});

it("aborts requests across workspaces and never paints a late response", async () => {
  let resolve!: (response: Response) => void;
  const late = {
    promise: new Promise<Response>((r) => {
      resolve = r;
    }),
  };
  let signal: AbortSignal | undefined;
  vi.stubGlobal("fetch", (url: string, options: RequestInit) => {
    const workspace = new Headers(options.headers).get("X-Workspace-ID");
    if (url.endsWith("/me"))
      return Response.json({
        ...user,
        workspace_id: workspace,
        id: workspace === "w" ? "viewer-a" : "viewer-b",
      });
    if (workspace === "w") {
      signal = options.signal ?? undefined;
      return late.promise;
    }
    return Response.json({ data: { items: [], total: 0 } });
  });
  const { screen, rerender } = mount();
  await waitFor(() => expect(signal).toBeDefined());
  rerender(<Panel workspaceId="other" instanceId="instance" />);
  expect(signal?.aborted).toBe(true);
  expect(screen.queryByText("viewer-a")).toBeNull();
  await screen.findByText("没有符合条件的任务");
  await act(async () =>
    resolve(Response.json({ data: { items: [job], total: 1 } })),
  );
  expect(screen.queryByText("11111111")).toBeNull();
  expect(screen.getByText("viewer-b")).toBeTruthy();
});

it("revalidates the viewer before revealing jobs and hides ungranted commands", async () => {
  let current = user;
  const commands: string[] = [];
  vi.stubGlobal("fetch", (url: string, options: RequestInit) => {
    if (url.endsWith("/me")) return Response.json(current);
    commands.push(JSON.parse(String(options.body)).operation);
    current = { ...user, id: "viewer-b", operations: ["session.read"] };
    return Response.json({ data: { items: [job], total: 1 } });
  });
  const { screen } = mount();
  await screen.findByText("viewer-b");
  expect(screen.queryByText("viewer-a")).toBeNull();
  expect(screen.queryByText("11111111")).toBeNull();
  expect(screen.queryByText("采集能力")).toBeNull();
  expect(commands).toEqual(["list_crawl_jobs"]);
});

it("fails closed on an unexpected workspace and permits a fresh login", async () => {
  const api = vi
    .fn()
    .mockResolvedValueOnce(Response.json({ ...user, workspace_id: "wrong" }))
    .mockResolvedValueOnce(new Response("private", { status: 401 }));
  vi.stubGlobal("fetch", api);
  const { screen } = mount();
  await screen.findByText("当前会话没有访问权限。");
  fireEvent.click(screen.getByText("重试"));
  await screen.findByText("会话已失效，请重新登录。");
  expect(screen.queryByText("private")).toBeNull();
  expect(api).toHaveBeenCalledTimes(2);
});

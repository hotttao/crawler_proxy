import type { z } from "zod";
import {
  capabilities,
  details,
  type Job,
  jobs,
  results,
  type View,
  type Viewer,
  viewer,
} from "@/domains/infra/types";

const root = "/_saas/media-crawler";
const limit = 10;

export class PanelError extends Error {}

async function request(workspace: string, signal: AbortSignal, body?: string) {
  const response = await fetch(root + (body ? "/catalog" : "/me"), {
    method: body ? "POST" : "GET",
    headers: {
      "X-Workspace-ID": workspace,
      ...(body ? { "Content-Type": "application/json" } : {}),
    },
    body,
    signal,
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error",
  });
  if (!response.ok) {
    const messages: Record<number, string> = {
      401: "expired",
      403: "denied",
      404: "missing",
      413: "tooLarge",
    };
    throw new PanelError(messages[response.status] ?? "failed");
  }
  return response.json();
}

export async function identify(workspace: string, signal: AbortSignal) {
  if (!workspace.trim()) throw new PanelError("denied");
  const me = viewer.parse(await request(workspace, signal));
  if (
    me.workspace_id !== workspace ||
    !me.operations.includes("session.read")
  ) {
    throw new PanelError("denied");
  }
  return me;
}

export function viewerKey(me: Viewer) {
  return JSON.stringify([me.workspace_id, me.id, me.operations.toSorted()]);
}

export async function readPage(me: Viewer, view: View, signal: AbortSignal) {
  async function query<T>(
    operation: string,
    args: object,
    schema: z.ZodType<T>,
  ) {
    if (!me.operations.includes(operation)) throw new PanelError("denied");
    const body = JSON.stringify({ operation, arguments: args });
    const response = await request(me.workspace_id, signal, body);
    return schema.parse(response.data);
  }
  if (view.kind === "capabilities") {
    return {
      kind: view.kind,
      ...(await query("list_crawl_capabilities", {}, capabilities)),
    };
  }
  const paging = { limit, offset: view.offsets.at(-1) };
  if (view.kind === "list") {
    const args = view.status ? { ...paging, status: view.status } : paging;
    return { kind: view.kind, ...(await query("list_crawl_jobs", args, jobs)) };
  }
  let job: Job | undefined;
  if (me.operations.includes("get_crawl_jobs")) {
    const {
      items: [item],
    } = await query("get_crawl_jobs", { job_ids: [view.id] }, details);
    if (item.error?.code === "not_found") throw new PanelError("missing");
    if (!item.data || item.data.job_id !== view.id || item.error)
      throw new PanelError("failed");
    job = item.data;
  }
  const page = me.operations.includes("list_crawl_results")
    ? await query("list_crawl_results", { ...paging, job_id: view.id }, results)
    : null;
  return { kind: view.kind, job, page };
}

export type Page = Awaited<ReturnType<typeof readPage>>;

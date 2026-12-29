import { z } from "zod";

export const viewer = z.object({
  id: z.string().min(1),
  workspace_id: z.string().min(1),
  operations: z.array(z.string()),
});
export type Viewer = z.infer<typeof viewer>;

export const statuses = [
  "queued",
  "running",
  "cancelling",
  "succeeded",
  "failed",
  "cancelled",
  "interrupted",
] as const;

export const job = z.object({
  job_id: z.string().uuid(),
  platform: z.string(),
  operation: z.string(),
  status: z.enum(statuses),
  partial: z.boolean(),
  created_at: z.string(),
  finished_at: z.string().optional(),
  error_code: z.string().optional(),
});
export type Job = z.infer<typeof job>;

const page = z.object({
  total: z.number().int().nonnegative(),
  next_offset: z.number().int().positive().optional(),
});
export const jobs = page.extend({ items: z.array(job) });
export const details = z.object({
  items: z
    .array(
      z.object({
        index: z.literal(0),
        data: job.optional(),
        error: z.object({ code: z.string() }).optional(),
      }),
    )
    .length(1),
});

export const results = page.extend({
  status: z.enum(statuses),
  partial: z.boolean(),
  items: z.array(
    z.object({
      item_index: z.number().int(),
      kind: z.string(),
      fields: z
        .object({
          aweme_id: z.string().optional(),
          observed_at: z.string().optional(),
          title: z.string().optional(),
          has_product: z.enum(["true", "false"]).optional(),
        })
        .optional(),
    }),
  ),
});

export const capabilities = z.object({
  ready: z.boolean(),
  items: z.array(
    z.object({
      platform: z.string(),
      operation: z.string(),
      max_items: z.number().int(),
      comments: z.boolean(),
    }),
  ),
});

export type ListView = { kind: "list"; status: string; offsets: number[] };
export type View =
  | ListView
  | { kind: "capabilities" }
  | { kind: "detail"; id: string; previous: ListView; offsets: number[] };

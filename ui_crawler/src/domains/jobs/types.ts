import { z } from "zod";
export const jobSchema = z.object({
  id: z.string(),
  platform: z.string(),
  operation: z.string(),
  status: z.enum([
    "queued",
    "running",
    "succeeded",
    "failed",
    "cancelling",
    "cancelled",
    "interrupted",
  ]),
  created_at: z.string(),
  error_code: z.string().nullable().optional(),
});
export type Job = z.infer<typeof jobSchema>;
export interface CreateJob {
  platform: string;
  operation: "search" | "detail";
  credential_id: string;
  params: {
    keywords?: string;
    urls?: string[];
    max_items: number;
    comments: boolean;
  };
}

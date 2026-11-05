import { z } from "zod";
import { type CreateJob, jobSchema } from "@/domains/jobs/types";
import { request } from "@/foundation/lib/api-client";

export const listJobs = () =>
  request(
    "/crawler-api/v1/jobs?limit=100",
    z.object({
      items: z.array(jobSchema).default([]),
      total: z.number().default(0),
    }),
  );
export const createJob = (body: CreateJob) =>
  request(
    "/crawler-api/v1/jobs",
    z.object({ job_id: z.string(), status: z.string() }),
    { method: "POST", body: JSON.stringify(body) },
  );
export const cancelJob = (id: string) =>
  request(
    `/crawler-api/v1/jobs/${encodeURIComponent(id)}/cancel`,
    z.object({ status: z.string() }),
    { method: "POST" },
  );
export const listCredentials = () =>
  request(
    "/crawler-api/v1/credentials",
    z.object({
      items: z
        .array(
          z.object({
            id: z.string(),
            platform: z.string(),
            status: z.string(),
            browser_id: z.string(),
          }),
        )
        .default([]),
    }),
  );

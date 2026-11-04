import { z } from "zod";
import { request } from "@/foundation/lib/api-client";

export const getResults = (jobId: string) =>
  request(
    `/crawler-api/v1/jobs/${encodeURIComponent(jobId)}/results?limit=100`,
    z.object({
      items: z.array(
        z.object({ kind: z.string(), payload: z.record(z.unknown()) }),
      ),
      total: z.number(),
    }),
  );

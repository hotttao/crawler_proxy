import { z } from "zod";
import { productObservationSchema } from "@/domains/results/types";
import { request } from "@/foundation/lib/api-client";

export const getResults = (jobId: string) =>
  request(
    `/crawler-api/v1/jobs/${encodeURIComponent(jobId)}/results?limit=100`,
    z.object({
      items: z
        .array(
          z
            .object({
              kind: z.string(),
              payload_json: z
                .string()
                .transform((value) => JSON.parse(value))
                .pipe(z.record(z.unknown())),
            })
            .transform((item) => ({
              ...item,
              observation:
                item.kind === "douyin_products"
                  ? productObservationSchema.parse(item.payload_json)
                  : null,
            })),
        )
        .default([]),
      total: z.number().default(0),
    }),
  );

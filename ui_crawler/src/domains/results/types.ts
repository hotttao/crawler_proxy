import { z } from "zod";

export const productObservationSchema = z.object({
  aweme_id: z.string(),
  has_product: z.boolean(),
  observed_at: z.string(),
  products: z.array(
    z.object({
      product_id: z.string(),
      promotion_id: z.string(),
      title: z.string(),
      elastic_title: z.string(),
      image_uri: z.string(),
      image_urls: z
        .array(z.string())
        .transform((urls) => urls.filter((url) => /^https?:\/\//.test(url))),
      category: z.object({
        FirstCName: z.string(),
        SecondCName: z.string(),
        ThirdCName: z.string(),
        FourthCName: z.string(),
      }),
      price_raw: z.union([z.string(), z.number()]).nullable(),
      price_unit: z.string().nullable(),
    }),
  ),
});
export type ProductObservation = z.infer<typeof productObservationSchema>;

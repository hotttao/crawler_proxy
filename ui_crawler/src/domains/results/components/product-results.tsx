import { useTranslation } from "react-i18next";
import type { ProductObservation } from "@/domains/results/types";

export function ProductResults({
  observation,
}: {
  observation: ProductObservation;
}) {
  const { t } = useTranslation();
  return (
    <section>
      <h2>{t("products.title")}</h2>
      <p className="small muted">
        {t("products.video")}: {observation.aweme_id} · {t("products.observed")}
        : {new Date(observation.observed_at).toLocaleString()}
      </p>
      {!observation.has_product && <p>{t("products.none")}</p>}
      {observation.products.map((product, index) => (
        <article className="record" key={`${product.product_id}-${index}`}>
          <h3>
            {product.title || product.elastic_title || t("products.missing")}
          </h3>
          {product.image_urls.length ? (
            <div>
              {product.image_urls.map((url) => (
                <img
                  key={url}
                  src={url}
                  alt={product.title}
                  loading="lazy"
                  referrerPolicy="no-referrer"
                  style={{
                    width: 160,
                    height: 160,
                    objectFit: "contain",
                    maxWidth: "100%",
                  }}
                />
              ))}
            </div>
          ) : (
            <p className="small muted">{t("products.noImage")}</p>
          )}
          <dl style={{ overflowWrap: "anywhere" }}>
            <dt>{t("products.id")}</dt>
            <dd>{product.product_id || t("products.missing")}</dd>
            <dt>{t("products.promotion")}</dt>
            <dd>{product.promotion_id || t("products.missing")}</dd>
            <dt>{t("products.category")}</dt>
            <dd>
              {Object.values(product.category).filter(Boolean).join(" / ") ||
                t("products.missing")}
            </dd>
            <dt>{t("products.price")}</dt>
            <dd>
              {product.price_raw ?? t("products.missing")}{" "}
              {product.price_unit ?? t("products.unknownUnit")}
            </dd>
            <dt>{t("products.imageUri")}</dt>
            <dd>{product.image_uri || t("products.missing")}</dd>
          </dl>
        </article>
      ))}
    </section>
  );
}

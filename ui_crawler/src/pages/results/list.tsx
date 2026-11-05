import { FileSearch } from "lucide-react";
import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router-dom";
import { ProductResults } from "@/domains/results/components/product-results";
import { getResults } from "@/domains/results/lib/api";
import { RequestError } from "@/foundation/components/request-state";
import { useResource } from "@/foundation/hooks/use-resource";

function JobResults({ jobId }: { jobId: string }) {
  const { t } = useTranslation();
  const load = useCallback(() => getResults(jobId), [jobId]);
  const { data, error, loading, reload } = useResource(load);
  if (error) return <RequestError error={error} retry={reload} />;
  if (loading)
    return (
      <p className="empty" role="status">
        {t("common.loading")}
      </p>
    );
  if (!data?.items.length)
    return (
      <div className="empty">
        <FileSearch size={30} />
        <h2>{t("results.empty")}</h2>
        <p>{t("results.emptyHint")}</p>
      </div>
    );
  return (
    <>
      <div className="panel-footer">
        {t("results.total", { count: data.total })}
      </div>
      <div className="records">
        {data.items.map((item, index) => (
          <article className="record" key={`${item.kind}-${index}`}>
            <div className="record-heading">
              <span className="muted small">
                #{String(index + 1).padStart(2, "0")}
              </span>
              <span className="badge">{item.kind}</span>
            </div>
            {item.observation ? (
              <ProductResults observation={item.observation} />
            ) : (
              <pre>{JSON.stringify(item.payload_json, null, 2)}</pre>
            )}
          </article>
        ))}
      </div>
    </>
  );
}

export function ResultsPage() {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const jobId = params.get("job_id");
  return (
    <>
      <div className="page-heading">
        <div>
          <p className="eyebrow">{t("sections.results")}</p>
          <h1>{t("results.title")}</h1>
          <p className="muted">
            {jobId
              ? t("results.task", { id: jobId })
              : t("results.description")}
          </p>
        </div>
        <Link className="button secondary" to="/jobs">
          {t("jobs.title")}
        </Link>
      </div>
      <section className="panel">
        {jobId ? (
          <JobResults jobId={jobId} />
        ) : (
          <div className="empty">
            <FileSearch size={30} />
            <h2>{t("results.chooseTask")}</h2>
            <p>{t("results.chooseHint")}</p>
            <Link className="text-link" to="/jobs">
              {t("results.goTasks")}
            </Link>
          </div>
        )}
      </section>
    </>
  );
}

import { ArrowUpRight, Plus, RefreshCw, ScanLine } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { cancelJob, listJobs } from "@/domains/jobs/lib/api";
import { RequestError } from "@/foundation/components/request-state";
import { useResource } from "@/foundation/hooks/use-resource";

export function JobsPage() {
  const { t } = useTranslation();
  const { data, error, loading, reload } = useResource(listJobs);
  useEffect(() => {
    if (
      !data?.items.some((job) =>
        ["queued", "running", "cancelling"].includes(job.status),
      )
    )
      return;
    const timer = setTimeout(reload, 2000);
    return () => clearTimeout(timer);
  }, [data, reload]);
  const [filter, setFilter] = useState("all");
  const [pending, setPending] = useState("");
  const [actionError, setActionError] = useState<unknown>(null);
  const jobs = (data?.items || []).filter(
    (job) =>
      filter === "all" ||
      (filter === "active"
        ? ["queued", "running", "cancelling"].includes(job.status)
        : job.status === filter),
  );
  return (
    <>
      <div className="page-heading">
        <div>
          <p className="eyebrow">{t("sections.tasks")}</p>
          <h1>{t("jobs.title")}</h1>
          <p className="muted">{t("jobs.description")}</p>
        </div>
        <Link className="button primary" to="/jobs/new">
          <Plus size={16} />
          {t("jobs.new")}
        </Link>
      </div>
      <section className="panel">
        <div className="toolbar">
          <div className="filters">
            {["all", "active", "succeeded", "failed"].map((value) => (
              <button
                className={filter === value ? "selected" : ""}
                key={value}
                type="button"
                onClick={() => setFilter(value)}
              >
                {t(`filters.${value}`)}
              </button>
            ))}
          </div>
          <button
            className="icon-button"
            aria-label={t("common.refresh")}
            type="button"
            disabled={loading}
            onClick={reload}
          >
            <RefreshCw size={16} />
          </button>
        </div>
        {error ? (
          <RequestError error={error} retry={reload} />
        ) : loading ? (
          <p className="empty" role="status">
            {t("common.loading")}
          </p>
        ) : !jobs.length ? (
          <div className="empty">
            <ScanLine size={30} />
            <h2>{t("jobs.empty")}</h2>
            <p>{t("jobs.emptyHint")}</p>
            <Link to="/jobs/new" className="text-link">
              {t("jobs.new")} <ArrowUpRight size={14} />
            </Link>
          </div>
        ) : (
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>{t("jobs.id")}</th>
                  <th>{t("jobs.platform")}</th>
                  <th>{t("jobs.operation")}</th>
                  <th>{t("jobs.status")}</th>
                  <th>{t("jobs.created")}</th>
                  <th>{t("jobs.actions")}</th>
                </tr>
              </thead>
              <tbody>
                {jobs.map((job) => (
                  <tr key={job.id}>
                    <td>
                      <code>{job.id.slice(0, 8)}</code>
                    </td>
                    <td>
                      {t(`platforms.${job.platform}`, {
                        defaultValue: job.platform,
                      })}
                    </td>
                    <td>
                      {t(`operations.${job.operation}`, {
                        defaultValue: job.operation,
                      })}
                    </td>
                    <td>
                      <span className={`badge ${job.status}`}>
                        {t(`status.${job.status}`)}
                      </span>
                      {job.error_code && (
                        <p className="small muted">{job.error_code}</p>
                      )}
                    </td>
                    <td className="muted">
                      {new Date(job.created_at).toLocaleString()}
                    </td>
                    <td>
                      <div className="row-actions">
                        <Link
                          className="text-link"
                          to={`/results?job_id=${encodeURIComponent(job.id)}`}
                        >
                          {t("jobs.results")}
                        </Link>
                        {["queued", "running"].includes(job.status) && (
                          <button
                            className="text-button danger"
                            disabled={pending === job.id}
                            type="button"
                            onClick={async () => {
                              if (!window.confirm(t("jobs.confirmCancel")))
                                return;
                              setPending(job.id);
                              setActionError(null);
                              try {
                                await cancelJob(job.id);
                                reload();
                              } catch (failure) {
                                setActionError(failure);
                              } finally {
                                setPending("");
                              }
                            }}
                          >
                            {t("jobs.cancel")}
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {Boolean(actionError) && <RequestError error={actionError} />}
        {data && (
          <div className="panel-footer">
            {t("jobs.total", { count: data.total })}
          </div>
        )}
      </section>
    </>
  );
}

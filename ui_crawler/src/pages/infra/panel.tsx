import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  CircleUserRound,
  Inbox,
  Layers,
  RefreshCw,
  ScanLine,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { usePage, useViewer } from "@/domains/infra/hooks/use-reader";
import { type Page, viewerKey } from "@/domains/infra/lib/api";
import {
  type Job,
  type ListView,
  statuses,
  type View,
  type Viewer,
} from "@/domains/infra/types";

const list = (status = ""): ListView => ({
  kind: "list",
  status,
  offsets: [0],
});

function Notice({ error, retry }: { error?: string; retry: () => void }) {
  const { t } = useTranslation();
  return error ? (
    <div role="alert" className="notice">
      {t(`infra.${error}`)}
      <button type="button" onClick={retry}>
        {t("common.retry")}
      </button>
    </div>
  ) : (
    <p role="status" className="notice">
      {t("common.loading")}
    </p>
  );
}

export function Panel({ workspace }: { workspace: string }) {
  const { t } = useTranslation();
  const { data, error, refresh } = useViewer(workspace);
  return (
    <main>
      <header>
        <ScanLine size={22} />
        <h1>{t("infra.title")}</h1>
        <span className="label">{t("infra.readonly")}</span>
        <button
          type="button"
          className="refresh"
          onClick={refresh}
          aria-label={t("infra.refresh")}
        >
          <RefreshCw size={16} />
        </button>
      </header>
      {data ? (
        <Reader key={viewerKey(data)} me={data} refresh={refresh} />
      ) : (
        <Notice error={error} retry={refresh} />
      )}
    </main>
  );
}

type ReaderProps = { me: Viewer; refresh: () => void };
type ViewProps = { view: View; navigate: (view: View) => void };

function Reader({ me, refresh }: ReaderProps) {
  const { t } = useTranslation();
  const canList = me.operations.includes("list_crawl_jobs");
  const canDiscover = me.operations.includes("list_crawl_capabilities");
  const [view, navigate] = useState<View>(() =>
    canList ? list() : { kind: "capabilities" },
  );
  return (
    <>
      <div className="identity">
        <span>
          <CircleUserRound size={15} />
          {t("infra.viewer")} <b>{me.id}</b>
        </span>
        <span>
          <Layers size={15} />
          {t("infra.workspace")} <b>{me.workspace_id}</b>
        </span>
      </div>
      {!canList && !canDiscover ? (
        <Notice error="denied" retry={refresh} />
      ) : (
        <>
          <nav>
            {canList && (
              <button
                type="button"
                aria-pressed={view.kind !== "capabilities"}
                onClick={() => navigate(list())}
              >
                {t("infra.list")}
              </button>
            )}
            {canDiscover && (
              <button
                type="button"
                aria-pressed={view.kind === "capabilities"}
                onClick={() => navigate({ kind: "capabilities" })}
              >
                {t("infra.capabilities")}
              </button>
            )}
          </nav>
          {view.kind === "list" && (
            <select
              aria-label={t("infra.status")}
              value={view.status}
              onChange={(e) => navigate(list(e.target.value))}
            >
              <option value="">{t("infra.all")}</option>
              {statuses.map((status) => (
                <option key={status} value={status}>
                  {t(`status.${status}`)}
                </option>
              ))}
            </select>
          )}
          {view.kind === "detail" && (
            <button
              type="button"
              className="back"
              onClick={() => navigate(view.previous)}
            >
              <ArrowLeft size={15} />
              {t("infra.back")}
            </button>
          )}
          <Content
            key={JSON.stringify(view)}
            me={me}
            view={view}
            navigate={navigate}
            refresh={refresh}
          />
        </>
      )}
    </>
  );
}

function Content({ me, view, navigate, refresh }: ReaderProps & ViewProps) {
  const { t } = useTranslation();
  const { data, error } = usePage(me, view, refresh);
  if (!data) return <Notice error={error} retry={refresh} />;
  if (data.kind === "capabilities") {
    return (
      <>
        <h2>{t(data.ready ? "infra.ready" : "infra.unavailable")}</h2>
        {!data.items.length && (
          <p className="notice">{t("infra.noCapabilities")}</p>
        )}
        {data.items.map((item) => (
          <article key={JSON.stringify(item)}>
            <strong>
              {t(`platforms.${item.platform}`, item.platform)} ·{" "}
              {t(`operations.${item.operation}`, item.operation)}
            </strong>
            <p>
              {t("infra.maxItems", { count: item.max_items })} ·{" "}
              {t(item.comments ? "infra.comments" : "infra.noComments")}
            </p>
          </article>
        ))}
      </>
    );
  }
  if (data.kind === "list" && view.kind === "list") {
    const canOpen =
      me.operations.includes("get_crawl_jobs") ||
      me.operations.includes("list_crawl_results");
    return (
      <>
        {!data.items.length && (
          <div className="notice">
            <Inbox />
            {t("infra.empty")}
          </div>
        )}
        {data.items.map((job) => (
          <article key={job.job_id}>
            <Summary job={job} />
            {canOpen && (
              <button
                type="button"
                className="open"
                onClick={() =>
                  navigate({
                    kind: "detail",
                    id: job.job_id,
                    previous: view,
                    offsets: [0],
                  })
                }
              >
                {t("infra.open")}
                <ChevronRight size={14} />
              </button>
            )}
          </article>
        ))}
        <Pager view={view} navigate={navigate} page={data} />
      </>
    );
  }
  if (data.kind === "detail" && view.kind === "detail") {
    return (
      <>
        {data.job && (
          <article>
            <Summary job={data.job} detail />
          </article>
        )}
        {data.page && (
          <>
            <Results page={data.page} />
            <Pager view={view} navigate={navigate} page={data.page} />
          </>
        )}
      </>
    );
  }
  return null;
}

function Summary({ job, detail }: { job: Job; detail?: boolean }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="heading">
        <strong>
          {t(`platforms.${job.platform}`, job.platform)} ·{" "}
          {t(`operations.${job.operation}`, job.operation)}
        </strong>
        <span className={`label ${job.status}`}>
          {t(`status.${job.status}`)}
        </span>
        {job.partial && <span className="label">{t("infra.partial")}</span>}
      </div>
      <code title={job.job_id}>
        {detail ? job.job_id : job.job_id.slice(0, 8)}
      </code>
      <p>
        {t("jobs.created")} · <Time value={job.created_at} />
      </p>
      {detail && job.finished_at && (
        <p>
          {t("infra.finished")} · <Time value={job.finished_at} />
        </p>
      )}
      {detail && job.error_code && <code>{job.error_code}</code>}
    </>
  );
}

function Time({ value }: { value: string }) {
  const { i18n } = useTranslation();
  return (
    <time dateTime={value}>
      {new Date(value).toLocaleString(i18n.language)}
    </time>
  );
}

type ResultPage = NonNullable<Extract<Page, { kind: "detail" }>["page"]>;

function Results({ page }: { page: ResultPage }) {
  const { t } = useTranslation();
  return (
    <>
      <h2>
        {t("results.title")} · {page.total}
      </h2>
      {page.partial && <p>{t("infra.partial")}</p>}
      {!page.items.length && <p className="notice">{t("results.empty")}</p>}
      {page.items.map(({ item_index, kind, fields }) => {
        const products = kind === "douyin_products";
        const video = kind === "douyin_aweme" || kind === "video";
        const product = fields?.has_product;
        return (
          <article key={item_index}>
            <strong>
              #{item_index} ·{" "}
              {products
                ? t("infra.products")
                : video
                  ? fields?.title || t("infra.video")
                  : t("infra.unknown")}
            </strong>
            {products && (
              <p>
                {t(
                  product === "true"
                    ? "infra.productYes"
                    : product === "false"
                      ? "infra.productNo"
                      : "infra.productUnknown",
                )}
              </p>
            )}
            {fields?.aweme_id && (
              <p>
                {t("products.video")} · <code>{fields.aweme_id}</code>
              </p>
            )}
            {fields?.observed_at && (
              <p>
                {t("products.observed")} · <Time value={fields.observed_at} />
              </p>
            )}
          </article>
        );
      })}
    </>
  );
}

function Pager({
  view,
  navigate,
  page,
}: ViewProps & {
  page: { items: unknown[]; total: number; next_offset?: number };
}) {
  const { t } = useTranslation();
  if (view.kind === "capabilities") return null;
  const { offsets } = view;
  const offset = offsets.at(-1) ?? 0;
  const next = page.next_offset;
  if (!page.items.length && !offset) return null;
  return (
    <footer>
      <button
        type="button"
        aria-label={t("infra.previous")}
        disabled={offsets.length < 2}
        onClick={() => navigate({ ...view, offsets: offsets.slice(0, -1) })}
      >
        <ChevronLeft size={16} />
      </button>
      <span>
        {t("infra.range", {
          first: page.items.length ? offset + 1 : 0,
          last: page.items.length ? offset + page.items.length : 0,
          total: page.total,
        })}
      </span>
      <button
        type="button"
        aria-label={t("infra.next")}
        disabled={!next || next <= offset}
        onClick={() =>
          next && navigate({ ...view, offsets: [...offsets, next] })
        }
      >
        <ChevronRight size={16} />
      </button>
    </footer>
  );
}

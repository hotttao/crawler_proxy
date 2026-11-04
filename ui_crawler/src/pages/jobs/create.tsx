import { ArrowLeft, ArrowUpRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { useJobForm } from "@/domains/jobs/hooks/use-job-form";
import { listCredentials } from "@/domains/jobs/lib/api";
import { RequestError } from "@/foundation/components/request-state";
import { useResource } from "@/foundation/hooks/use-resource";

export function CreateJobPage() {
  const { t } = useTranslation();
  const form = useJobForm();
  const credentials = useResource(listCredentials);
  const available = (credentials.data?.items || []).filter(
    (item) => item.platform === form.platform && item.status === "active",
  );
  return (
    <>
      <Link className="back-link" to="/jobs">
        <ArrowLeft size={15} />
        {t("jobs.title")}
      </Link>
      <div className="page-heading">
        <div>
          <p className="eyebrow">{t("sections.newTask")}</p>
          <h1>{t("jobs.new")}</h1>
          <p className="muted">{t("form.description")}</p>
        </div>
      </div>
      <form className="panel job-form" onSubmit={form.submit}>
        <fieldset disabled={form.saving || credentials.loading}>
          <div className="form-section">
            <div>
              <h2>{t("form.targetTitle")}</h2>
              <p className="muted small">{t("form.targetHint")}</p>
            </div>
            <div className="fields">
              <div className="field-row">
                <label>
                  {t("jobs.platform")}
                  <select
                    value={form.platform}
                    onChange={(event) => form.setPlatform(event.target.value)}
                  >
                    {["dy", "xhs", "bili", "ks", "wb", "tieba", "zhihu"].map(
                      (platform) => (
                        <option value={platform} key={platform}>
                          {t(`platforms.${platform}`)}
                        </option>
                      ),
                    )}
                  </select>
                </label>
                <label>
                  {t("jobs.operation")}
                  <select
                    value={form.operation}
                    onChange={(event) =>
                      form.setOperation(
                        event.target.value as "search" | "detail",
                      )
                    }
                  >
                    <option value="detail">{t("operations.detail")}</option>
                    <option value="search">{t("operations.search")}</option>
                  </select>
                </label>
              </div>
              <label>
                {t(form.operation === "detail" ? "form.urls" : "form.keywords")}
                <textarea
                  key={form.operation}
                  name="target"
                  required
                  rows={4}
                  placeholder={t(
                    form.operation === "detail"
                      ? "form.urlsPlaceholder"
                      : "form.keywordsPlaceholder",
                  )}
                />
              </label>
            </div>
          </div>
          <div className="form-section">
            <div>
              <h2>{t("form.settings")}</h2>
              <p className="muted small">{t("form.settingsHint")}</p>
            </div>
            <div className="fields">
              <label>
                {t("form.credential")}
                <select
                  name="credential_id"
                  required
                  key={form.platform}
                  defaultValue=""
                >
                  <option value="" disabled>
                    {t("form.chooseCredential")}
                  </option>
                  {available.map((item) => (
                    <option value={item.id} key={item.id}>
                      {t(`platforms.${item.platform}`)} ·{" "}
                      {item.browser_id.slice(0, 8)}
                    </option>
                  ))}
                </select>
              </label>
              {!credentials.loading &&
                !credentials.error &&
                !available.length && (
                  <p className="small muted">{t("form.noCredential")}</p>
                )}
              <label>
                {t("form.maxItems")}
                <input
                  type="number"
                  name="max_items"
                  min="1"
                  max="100"
                  defaultValue="20"
                  required
                />
              </label>
              <label className="checkbox">
                <input type="checkbox" name="comments" />
                {t("form.comments")}
              </label>
            </div>
          </div>
        </fieldset>
        {Boolean(credentials.error) && (
          <RequestError error={credentials.error} retry={credentials.reload} />
        )}
        {Boolean(form.error) && <RequestError error={form.error} />}
        <div className="form-actions">
          <Link className="button secondary" to="/jobs">
            {t("common.back")}
          </Link>
          <button
            className="primary"
            type="submit"
            disabled={form.saving || credentials.loading || !available.length}
          >
            {t(form.saving ? "form.submitting" : "form.submit")}
            <ArrowUpRight size={15} />
          </button>
        </div>
      </form>
    </>
  );
}

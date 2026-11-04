import { useTranslation } from "react-i18next";
import { ApiError } from "@/foundation/lib/api-client";

export function RequestError({
  error,
  retry,
}: {
  error: unknown;
  retry?: () => void;
}) {
  const { t } = useTranslation();
  const key =
    error instanceof ApiError
      ? {
          401: "unauthorized",
          403: "forbidden",
          404: "notReady",
          503: "unavailable",
        }[error.status] || "failed"
      : "failed";
  return (
    <div className="request-error" role="alert">
      <strong>{t(`errors.${key}`)}</strong>
      {retry && (
        <button className="secondary" type="button" onClick={retry}>
          {t("common.retry")}
        </button>
      )}
    </div>
  );
}

import { ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Navigate, Route, Routes } from "react-router-dom";
import { RequestError } from "@/foundation/components/request-state";
import { Shell } from "@/foundation/components/shell";
import { AuthProvider, useAuth } from "@/foundation/providers/auth-provider";
import { CreateJobPage } from "@/pages/jobs/create";
import { JobsPage } from "@/pages/jobs/list";
import { ResultsPage } from "@/pages/results/list";

function AuthenticatedApp() {
  const { t } = useTranslation();
  const auth = useAuth();
  return (
    <Shell>
      {auth.loading ? (
        <p className="empty" role="status">
          {t("auth.checking")}
        </p>
      ) : auth.error ? (
        <section className="auth-panel">
          <ShieldCheck size={30} />
          <h1>{t("auth.title")}</h1>
          <p className="muted">{t("auth.description")}</p>
          <RequestError error={auth.error} retry={auth.retry} />
          <p className="small muted">{t("auth.hint")}</p>
        </section>
      ) : (
        <Routes>
          <Route path="/jobs" element={<JobsPage />} />
          <Route path="/jobs/new" element={<CreateJobPage />} />
          <Route path="/results" element={<ResultsPage />} />
          <Route path="*" element={<Navigate to="/jobs" replace />} />
        </Routes>
      )}
    </Shell>
  );
}
export default function App() {
  return (
    <AuthProvider>
      <AuthenticatedApp />
    </AuthProvider>
  );
}

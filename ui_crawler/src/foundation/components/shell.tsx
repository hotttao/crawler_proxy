import { ListTodo, ScanLine, Table2 } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { NavLink } from "react-router-dom";
import { useAuth } from "@/foundation/providers/auth-provider";

export function Shell({ children }: { children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const { user } = useAuth();
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="/">
          <span className="brand-mark">
            <ScanLine size={21} />
          </span>
          <span>
            Crawler<span className="brand-caption">MEDIA HARNESS</span>
          </span>
        </a>
        <p className="nav-caption">{t("shell.workspace")}</p>
        <nav aria-label={t("shell.navigation")}>
          <NavLink to="/jobs">
            <ListTodo size={17} />
            {t("jobs.title")}
          </NavLink>
          <NavLink to="/results">
            <Table2 size={17} />
            {t("results.title")}
          </NavLink>
        </nav>
        <div className="sidebar-footer">
          <span className="local-dot" />
          {t("shell.standalone")}
        </div>
      </aside>
      <div className="main-area">
        <header className="topbar">
          <span className="small muted">{t("shell.title")}</span>
          <div className="topbar-actions">
            <button
              className="text-button"
              type="button"
              onClick={() =>
                i18n.changeLanguage(
                  i18n.language === "zh-CN" ? "en-US" : "zh-CN",
                )
              }
            >
              {i18n.language === "zh-CN" ? "EN" : "中文"}
            </button>
            <span className="user">
              <span className="avatar">
                {user
                  ? (user.username || user.id).slice(0, 1).toUpperCase()
                  : "—"}
              </span>
              {user?.username || user?.id.slice(0, 8) || t("auth.notVerified")}
            </span>
          </div>
        </header>
        <main className="content">{children}</main>
        <footer className="app-footer">
          <span>{t("shell.footer")}</span>
          <span>media_agent</span>
        </footer>
      </div>
    </div>
  );
}

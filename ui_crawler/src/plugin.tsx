import { createInstance } from "i18next";
import { useState } from "react";
import { createPortal } from "react-dom";
import { I18nextProvider } from "react-i18next";
import en from "@/locales/en-US.json";
import zh from "@/locales/zh-CN.json";
import { Panel } from "@/pages/infra/panel";
import css from "@/pages/infra/panel.css?inline";

type Props = { workspaceId: string; instanceId: string };
type Host = {
  registerPanel: (panel: {
    id: string;
    label: () => string;
    component: typeof CrawlerPanel;
  }) => void;
  events?: { on: (name: string, callback: (value: unknown) => void) => void };
};
declare global {
  interface Window {
    tos: Host;
  }
}
const { tos } = window;
const i18n = createInstance();
const language = (value: unknown) =>
  String(value).startsWith("en") ? "en-US" : "zh-CN";
function translations({
  common,
  infra,
  jobs,
  operations,
  platforms,
  results,
  status,
  products,
}: typeof zh) {
  return {
    translation: {
      common,
      infra,
      jobs,
      operations,
      platforms,
      results,
      status,
      products,
    },
  };
}
void i18n.init({
  resources: { "zh-CN": translations(zh), "en-US": translations(en) },
  lng: language(document.documentElement.lang),
  fallbackLng: "en-US",
  interpolation: { escapeValue: false },
});
tos.events?.on(
  "lang.change",
  (value) => void i18n.changeLanguage(language(value)),
);

function CrawlerPanel({ workspaceId, instanceId }: Props) {
  const [root, setRoot] = useState<ShadowRoot | null>(null);
  return (
    <div
      style={{ height: "100%", overflow: "auto" }}
      ref={(el) => {
        if (el && !root)
          setRoot(el.shadowRoot ?? el.attachShadow({ mode: "open" }));
      }}
    >
      {root &&
        createPortal(
          <I18nextProvider i18n={i18n}>
            <style>{css}</style>
            <Panel
              key={JSON.stringify([workspaceId, instanceId])}
              workspace={workspaceId}
            />
          </I18nextProvider>,
          root,
        )}
    </div>
  );
}

tos.registerPanel({
  id: "media-crawler",
  label: () => "Media Crawler",
  component: CrawlerPanel,
});

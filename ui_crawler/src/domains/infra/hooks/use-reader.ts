import { useCallback, useEffect, useState } from "react";
import {
  identify,
  type Page,
  PanelError,
  readPage,
  viewerKey,
} from "@/domains/infra/lib/api";
import type { View, Viewer } from "@/domains/infra/types";

type State<T> = { data: T; error?: never } | { data?: never; error?: string };

function failure(error: unknown) {
  return { error: error instanceof PanelError ? error.message : "failed" };
}

export function useViewer(workspace: string) {
  const [state, setState] = useState<State<Viewer>>({});
  const [revision, setRevision] = useState(0);
  const refresh = useCallback(() => {
    setState({});
    setRevision((v) => v + 1);
  }, []);

  // biome-ignore lint/correctness/useExhaustiveDependencies: revision triggers an explicit session refresh.
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let timer: number;
    async function verify() {
      if (document.hidden) return;
      try {
        const me = await identify(workspace, signal);
        if (signal.aborted) return;
        setState((prior) =>
          prior.data && viewerKey(prior.data) === viewerKey(me)
            ? prior
            : { data: me },
        );
        timer = window.setTimeout(verify, 30000);
      } catch (error) {
        if (!signal.aborted) setState(failure(error));
      }
    }
    void verify();
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [workspace, refresh, revision]);
  return { ...state, refresh };
}

// The host only supplies workspace and instance IDs. Recheck the session
// before displaying private data, including after a same-workspace user switch.
export function usePage(me: Viewer, view: View, refresh: () => void) {
  const [state, setState] = useState<State<Page>>({});
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    async function load() {
      try {
        const data = await readPage(me, view, signal);
        if (signal.aborted) return;
        const current = await identify(me.workspace_id, signal);
        if (signal.aborted) return;
        if (viewerKey(current) !== viewerKey(me)) refresh();
        else setState({ data });
      } catch (error) {
        if (!signal.aborted) setState(failure(error));
      }
    }
    void load();
    return () => controller.abort();
  }, [me, view, refresh]);
  return state;
}

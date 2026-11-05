import { useCallback, useEffect, useState } from "react";

export function useResource<T>(load: () => Promise<T>) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt explicitly retries the network request.
  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);
    setData(null);
    load().then(
      (result) => {
        if (active) {
          setData(result);
          setLoading(false);
        }
      },
      (failure) => {
        if (active) {
          setError(failure);
          setLoading(false);
        }
      },
    );
    return () => {
      active = false;
    };
  }, [load, attempt]);
  const reload = useCallback(() => setAttempt((value) => value + 1), []);
  return {
    data,
    error,
    loading,
    reload,
  };
}

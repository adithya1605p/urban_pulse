import { useEffect, useState } from 'react';

type Result<T> = { data: T; error?: never } | { data?: never; error: string };

export function usePublicQuery<T>(load: ((signal: AbortSignal) => Promise<T>) | null, intervalMs?: number) {
  const [result, setResult] = useState<{ load: typeof load; value: Result<T> }>();
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!load) return;
    const controller = new AbortController();
    let timer: number | undefined;
    let running = false;

    const fetchData = async () => {
      if (controller.signal.aborted || running || (intervalMs && document.hidden)) return;
      window.clearTimeout(timer);
      running = true;
      try {
        const data = await load(controller.signal);
        if (!controller.signal.aborted) setResult({ load, value: { data } });
      } catch (error) {
        if (!controller.signal.aborted) {
          const message = error instanceof Error && error.name !== 'TimeoutError'
            ? error.message : 'The data request timed out.';
          setResult({ load, value: { error: message } });
        }
      } finally {
        running = false;
        if (!controller.signal.aborted && intervalMs) {
          timer = window.setTimeout(fetchData, intervalMs);
        }
      }
    };

    void fetchData();
    if (intervalMs) document.addEventListener('visibilitychange', fetchData);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', fetchData);
    };
  }, [load, intervalMs, attempt]);

  const current = result?.load === load ? result?.value : undefined;
  return {
    data: current?.data,
    error: current?.error,
    retry: () => setAttempt(attempt => attempt + 1),
  };
}

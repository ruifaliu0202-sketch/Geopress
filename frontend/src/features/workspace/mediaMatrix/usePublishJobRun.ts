import { useCallback, useEffect, useRef, useState } from 'react';
import { createPublishJobRun, fetchPublishJobRun, streamPublishJobRunEvents } from '../../../api';
import type { PublishJobRunResponse } from '../../../types';
import { isTerminalPublishRun } from './publishWorkflowModel';

export function usePublishJobRun({
  token,
  workspaceId,
  onTerminal,
}: {
  token: string;
  workspaceId: string;
  onTerminal: () => void | Promise<void>;
}) {
  const [response, setResponse] = useState<PublishJobRunResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => () => abortRef.current?.abort(), []);

  const watch = useCallback(async (initial: PublishJobRunResponse) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setResponse(initial);
    if (isTerminalPublishRun(initial.run.status)) {
      await onTerminal();
      return;
    }
    try {
      await streamPublishJobRunEvents(token, workspaceId, initial.run.id, {
        signal: controller.signal,
        onEvent: (event) => {
          setResponse((current) => current ? {
            ...current,
            run: event.run ?? current.run,
            job: event.job ?? current.job,
            publishResult: event.publishResult ?? current.publishResult,
            events: event.event ? [...(current.events ?? []), event.event] : current.events,
          } : current);
        },
      });
      if (!controller.signal.aborted) {
        const latest = await fetchPublishJobRun(token, workspaceId, initial.run.id);
        setResponse(latest);
        await onTerminal();
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        setError(err instanceof Error ? err.message : '发布执行状态加载失败');
      }
    }
  }, [onTerminal, token, workspaceId]);

  const start = useCallback(async (jobId: string) => {
    setLoading(true);
    setError(null);
    try {
      const initial = await createPublishJobRun(token, workspaceId, jobId, {});
      void watch(initial);
      return initial;
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布重试启动失败');
      throw err;
    } finally {
      setLoading(false);
    }
  }, [token, watch, workspaceId]);

  const observe = useCallback(async (runId: string) => {
    setLoading(true);
    setError(null);
    try {
      const initial = await fetchPublishJobRun(token, workspaceId, runId);
      void watch(initial);
      return initial;
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布执行状态加载失败');
      throw err;
    } finally {
      setLoading(false);
    }
  }, [token, watch, workspaceId]);

  return { response, loading, error, start, observe, clearError: () => setError(null) };
}

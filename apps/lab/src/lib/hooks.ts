"use client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api, setCsrf, unwrap, type Message, type Me, type Send } from "./api";
import type { Locale } from "./i18n";

/** The signed-in user. Also restores the CSRF token after a page reload. */
export function useMe() {
  return useQuery({
    queryKey: ["me"],
    queryFn: async (): Promise<Me> => {
      const me = unwrap(await api.GET("/v1/me"));
      setCsrf(me.csrf_token);
      return me;
    },
  });
}

export const localeOf = (me?: Me): Locale => (me?.locale === "es" ? "es" : "en");

/** Open a server-sent-events stream. The browser reconnects by itself and resends Last-Event-ID. */
export function useStream(path: string | null, handlers: Record<string, (data: unknown) => void>, onOpen?: () => void) {
  const latest = useRef({ handlers, onOpen });
  latest.current = { handlers, onOpen };
  useEffect(() => {
    if (!path) return;
    const es = new EventSource(`/api${path}`, { withCredentials: true });
    for (const name of Object.keys(latest.current.handlers))
      es.addEventListener(name, (e) => latest.current.handlers[name]?.(JSON.parse((e as MessageEvent).data)));
    es.onopen = () => latest.current.onOpen?.();
    return () => es.close();
  }, [path]);
}

/** A send that follows the server: fetched once, then replaced by every `state` event. */
export function useSend(sendId: string) {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["send", sendId],
    queryFn: async (): Promise<Send> => unwrap(await api.GET("/v1/sends/{send_id}", { params: { path: { send_id: sendId } } })),
    refetchInterval: 5000, // a backstop if a proxy blocks the stream
  });
  useStream(`/v1/sends/${sendId}/events`, { state: (d) => qc.setQueryData(["send", sendId], d as Send) });
  return q;
}

/** Thread messages: fetched, then extended by stream events (deduplicated by sequence), plus a typing flag. */
export function useThread(threadId: string | null | undefined) {
  const qc = useQueryClient();
  const [typing, setTyping] = useState(false);
  const key = ["messages", threadId];
  const q = useQuery({
    queryKey: key,
    enabled: !!threadId,
    queryFn: async (): Promise<Message[]> =>
      unwrap(await api.GET("/v1/threads/{thread_id}/messages", { params: { path: { thread_id: threadId! } } })).messages,
  });
  const add = (m: Message) =>
    qc.setQueryData<Message[]>(key, (old = []) => (old.some((x) => x.sequence === m.sequence) ? old : [...old, m].sort((a, b) => a.sequence - b.sequence)));
  useStream(
    threadId ? `/v1/threads/${threadId}/events` : null,
    { message: (d) => { add(d as Message); setTyping(false); }, typing: (d) => setTyping((d as { typing: boolean }).typing) },
    () => qc.invalidateQueries({ queryKey: key }),
  );
  return { messages: q.data ?? [], typing, add, loading: q.isLoading };
}

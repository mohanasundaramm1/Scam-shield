"use client";
import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api, idempotencyKey, unwrap, type Message } from "@/lib/api";
import { useThread } from "@/lib/hooks";
import { t, type Locale } from "@/lib/i18n";
import { Button, Card, fieldClass } from "./ui";

export const MAX = 500;

/** Customer and agent text is always rendered as text nodes: React escapes it, and there is no HTML or Markdown path. */
export function Chat({ threadId, loc, active }: { threadId: string; loc: Locale; active: boolean }) {
  const { messages, typing, add } = useThread(threadId);
  const [text, setText] = useState("");
  const endRef = useRef<HTMLDivElement>(null);
  const lastAgent = [...messages].reverse().find((m) => m.role === "agent");
  const awaiting = !!lastAgent?.question_id && messages[messages.length - 1] === lastAgent;
  const post = useMutation({
    mutationFn: async (body: string) =>
      unwrap(await api.POST("/v1/threads/{thread_id}/messages", {
        params: { path: { thread_id: threadId }, header: { "Idempotency-Key": idempotencyKey() } },
        body: { text: body, question_id: lastAgent!.question_id as "Q1", reply_to_message_id: lastAgent!.message_id },
      })),
    onSuccess: (m: Message) => { add(m); setText(""); },
  });
  useEffect(() => { endRef.current?.scrollIntoView?.({ block: "end" }); }, [messages.length, typing]);
  const asked = new Set(messages.filter((m) => m.role === "agent" && /^Q[1-6]$/.test(m.question_id ?? "")).map((m) => m.question_id as string));
  const answeredN = [...asked].filter((q) => { const i = messages.findIndex((m) => m.role === "agent" && m.question_id === q); return messages.slice(i + 1).some((m) => m.role === "customer"); }).length;
  const lastQ = lastAgent?.question_id && /^Q[1-6]$/.test(lastAgent.question_id) ? Number(lastAgent.question_id.slice(1)) : asked.size;
  const agentState = typing ? t(loc, "agentThinking") : awaiting && active ? `${t(loc, "agentAsking", { n: lastQ })} · ${t(loc, "agentWaitingYou")}` : !active ? t(loc, "agentDone") : t(loc, "agentThinking");
  const canSend = active && awaiting && text.trim().length > 0 && text.length <= MAX && !post.isPending;
  return (
    <Card className="lg:sticky lg:top-24">
      <div className="mb-4 flex items-start gap-3 border-b border-line pb-4">
        <span aria-hidden className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-accent text-white">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none"><path d="M12 2.5 4.5 5.4v5.9c0 4.6 3.1 8.2 7.5 10.2 4.4-2 7.5-5.6 7.5-10.2V5.4L12 2.5Z" stroke="currentColor" strokeWidth="1.6" /></svg>
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="font-semibold">{t(loc, "agentName")}</h2>
          <p className="text-xs text-muted">{t(loc, "agentRole")}</p>
          <p className="mt-2 flex items-center gap-2 text-sm text-agent" aria-live="polite">{active && <span aria-hidden className="pulse-dot h-2 w-2 rounded-full bg-agent" />}{agentState}</p>
          <ol aria-hidden className="mt-2 flex gap-1.5">
            {[1, 2, 3, 4, 5, 6].map((n) => <li key={n} title={`Q${n}`} className={`h-1.5 flex-1 rounded-full ${n <= answeredN ? "bg-accent" : n === lastQ && active ? "bg-accent/40" : "bg-ink/10"}`} />)}
          </ol>
        </div>
      </div>
      <div role="log" aria-live="polite" aria-label={t(loc, "chatTitle")} className="grid max-h-[46vh] gap-3 overflow-y-auto pb-2">
        {messages.length === 0 && <p className="text-muted">{t(loc, "chatEmpty")}</p>}
        {messages.map((m) => (
          <div key={m.sequence} className={`max-w-[85%] whitespace-pre-wrap break-words rounded-2xl px-4 py-2.5 text-[15px] ${m.role === "customer" ? "justify-self-end rounded-br-md bg-accent text-white" : "justify-self-start rounded-bl-md bg-surface-2"}`}>
            <span className="sr-only">{m.role === "customer" ? t(loc, "you") : t(loc, "assistant")}: </span>{m.text}
          </div>
        ))}
        {typing && <p className="text-sm text-muted">{t(loc, "typing")}…</p>}
        <div ref={endRef} />
      </div>
      {active && awaiting && lastAgent?.quick_replies && lastAgent.quick_replies.length > 0 && (
        <div className="mt-3 flex flex-wrap gap-2">
          {lastAgent.quick_replies.map((q) => <Button key={q} variant="ghost" className="rounded-full px-6" disabled={post.isPending} onClick={() => post.mutate(q)}>{q}</Button>)}
        </div>
      )}
      {active && (
        <form className="mt-3 grid gap-1" onSubmit={(e) => { e.preventDefault(); if (canSend) post.mutate(text.trim()); }}>
          <label htmlFor="chat-input" className="text-sm text-muted">{t(loc, "inputLabel")}</label>
          <div className="flex gap-2">
            <input id="chat-input" className={fieldClass} value={text} maxLength={MAX} disabled={!awaiting} placeholder={awaiting ? t(loc, "inputPlaceholder") : t(loc, "waitNext")} onChange={(e) => setText(e.target.value)} />
            <Button type="submit" disabled={!canSend}>{t(loc, "sendMsg")}</Button>
          </div>
          <span className="text-xs text-muted">{t(loc, "charsLeft", { n: MAX - text.length })}</span>
          {post.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
        </form>
      )}
    </Card>
  );
}

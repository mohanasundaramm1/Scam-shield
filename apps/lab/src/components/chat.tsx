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
  const canSend = active && awaiting && text.trim().length > 0 && text.length <= MAX && !post.isPending;
  return (
    <Card>
      <h2 className="mb-3 flex items-center gap-2 text-lg font-semibold"><span aria-hidden className="pulse-dot h-2 w-2 rounded-full bg-agent" />{t(loc, "chatTitle")}</h2>
      <div role="log" aria-live="polite" aria-label={t(loc, "chatTitle")} className="grid max-h-[50vh] gap-3 overflow-y-auto pb-2">
        {messages.length === 0 && <p className="text-muted">{t(loc, "chatEmpty")}</p>}
        {messages.map((m) => (
          <div key={m.sequence} className={`max-w-[85%] whitespace-pre-wrap break-words rounded-2xl px-4 py-2 ${m.role === "customer" ? "justify-self-end bg-agent text-accent-ink" : "justify-self-start border border-agent/20 bg-agent/[0.07]"}`}>
            <span className="sr-only">{m.role === "customer" ? t(loc, "you") : t(loc, "assistant")}: </span>{m.text}
          </div>
        ))}
        {typing && <p className="text-sm text-muted">{t(loc, "typing")}…</p>}
        <div ref={endRef} />
      </div>
      {active && awaiting && lastAgent?.quick_replies && lastAgent.quick_replies.length > 0 && (
        <div className="mt-2 flex gap-2">
          {lastAgent.quick_replies.map((q) => <Button key={q} variant="ghost" disabled={post.isPending} onClick={() => post.mutate(q)}>{q}</Button>)}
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

"use client";
import { useMutation } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { api, idempotencyKey, unwrap, type Send } from "@/lib/api";
import { useThread } from "@/lib/hooks";
import { caseById, compare, nextTurn, SETTLED } from "@/lib/scenario";
import { Card, Status } from "./ui";

const TYPE_DELAY_MS = 900; // slow enough to watch

/** Scenario autopilot: types the case's scripted customer turns into the real chat, then compares the outcome. */
export function Autopilot({ caseId, send }: { caseId: string; send: Send }) {
  const c = caseById(caseId);
  const { messages, add } = useThread(send.thread_id);
  const [note, setNote] = useState<string | null>(null);
  const done = useRef(new Set<string>());
  const post = useMutation({
    mutationFn: async (t: { text: string; questionId: string; replyTo: string }) =>
      unwrap(await api.POST("/v1/threads/{thread_id}/messages", {
        params: { path: { thread_id: send.thread_id! }, header: { "Idempotency-Key": idempotencyKey() } },
        body: { text: t.text, question_id: t.questionId as "Q1", reply_to_message_id: t.replyTo },
      })),
    onSuccess: add,
  });
  // The check goes on after a warning moves the send to the fraud team: the agent keeps asking (frontend.md section 3.3).
  const active = !!c && (send.check_status === "active" || send.check_status === "escalated") && ["held_for_check", "paused_scam_check", "awaiting_callback"].includes(send.state);
  const step = c ? nextTurn(messages, c.turns) : { kind: "waiting" as const };
  useEffect(() => {
    if (!active) return;
    if (step.kind === "no_script") { setNote(`The script has no reply for ${step.label}. Type one yourself.`); return; }
    if (step.kind !== "type" || done.current.has(step.replyTo)) return;
    done.current.add(step.replyTo);
    const id = setTimeout(() => post.mutate(step), TYPE_DELAY_MS);
    return () => { clearTimeout(id); done.current.delete(step.replyTo); };
  }, [active, step.kind, step.kind === "type" ? step.replyTo : "", messages.length]); // eslint-disable-line react-hooks/exhaustive-deps

  if (!c) return <Card><p role="alert" className="text-bad">Unknown scenario {caseId}.</p></Card>;
  const route = typeof window === "undefined" ? "" : window.sessionStorage.getItem(`route:${caseId}`) ?? "";
  const finished = SETTLED.has(send.state);
  const rows = finished ? compare(c, { route, band: send.band, state: send.state, warning: send.warning_required ?? false }) : [];
  return (
    <Card>
      <h2 className="text-lg font-semibold">Scenario autopilot: <span className="font-mono">{c.id}</span></h2>
      <p className="text-sm text-muted">{c.category}{c.known_gap ? " · known gap (not graded)" : ""} · persona {c.persona_id} · {c.turns.length} scripted turns</p>
      {!finished && <p className="mt-2" role="status">{note ?? (c.turns.length ? "Typing the customer's turns as the agent asks…" : "This case needs no chat.")}</p>}
      {finished && (
        <div className="mt-3">
          <table className="w-full text-left text-sm">
            <thead className="text-muted"><tr><th>Check</th><th>Expected</th><th>Got</th><th /></tr></thead>
            <tbody>{rows.map((r) => <tr key={r.name} className="border-t border-line"><td>{r.name}</td><td className="font-mono">{r.expected}</td><td className="font-mono">{r.actual}</td><td><Status kind={r.ok ? "good" : "bad"}>{r.ok ? "match" : "differs"}</Status></td></tr>)}</tbody>
          </table>
          <p className="mt-2 text-xs text-muted">Score, signals and recorded answers: open the run inspector as lab admin.</p>
        </div>
      )}
      <p className="mt-3 text-sm"><Link className="text-agent underline" href="/start">Back to the role picker</Link></p>
    </Card>
  );
}

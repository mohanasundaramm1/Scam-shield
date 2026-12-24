"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { use, useState } from "react";
import { Shell } from "@/components/shell";
import { useCountdown } from "@/components/status-card";
import { Button, Card, fieldClass, ScreenNote, Status } from "@/components/ui";
import { api, ApiError, idempotencyKey, unwrap } from "@/lib/api";
import { ERROR_TEXT, OPEN_STATUSES, OUTCOMES, SEVERE, STATUS_TEXT } from "@/lib/cases";

const errText = (e: unknown) => (e instanceof ApiError ? ERROR_TEXT[e.code] ?? e.message : "Something went wrong.");
const H = ({ children }: { children: string }) => <h2 className="mb-2 text-lg font-semibold">{children}</h2>;

export default function CasePage({ params }: { params: Promise<{ caseId: string }> }) {
  const { caseId } = use(params);
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["case", caseId],
    queryFn: async () => unwrap(await api.GET("/v1/staff/cases/{case_id}", { params: { path: { case_id: caseId } } })),
    refetchInterval: 3000,
  });
  const refresh = () => { qc.invalidateQueries({ queryKey: ["case", caseId] }); qc.invalidateQueries({ queryKey: ["cases"] }); };
  const c = q.data;
  const sla = useCountdown(c?.summary.sla_due_at);
  const [cb, setCb] = useState({ used_phone_on_file: false, reached: false, outcome: "genuine_confirmed" as (typeof OUTCOMES)[number][0], notes: "" });
  const [note, setNote] = useState("");
  const [rej, setRej] = useState({ reason: "could_not_verify" as "scam_confirmed" | "customer_request" | "could_not_verify" | "other", confirmed_scam: false });
  const header = () => ({ "Idempotency-Key": idempotencyKey() });
  const path = { case_id: caseId };
  const log = useMutation({
    mutationFn: async () => unwrap(await api.POST("/v1/staff/cases/{case_id}/callbacks", { params: { path, header: header() }, body: cb })),
    onSuccess: refresh,
  });
  const approve = useMutation({
    mutationFn: async () => unwrap(await api.POST("/v1/staff/cases/{case_id}/approve", { params: { path, header: header() }, body: { evidence_revision: c!.evidence_revision, callback_id: c!.eligible_callback_id!, ...(note ? { note } : {}) } })),
    onSuccess: refresh,
  });
  const reject = useMutation({
    mutationFn: async () => unwrap(await api.POST("/v1/staff/cases/{case_id}/reject", { params: { path, header: header() }, body: rej })),
    onSuccess: refresh,
  });

  const open = !!c && OPEN_STATUSES.has(c.summary.status);
  const severe = !!c?.signals?.some((s) => SEVERE.has(s.code));
  return (
    <Shell role="fraud_officer">
      <Link href="/fraud" className="text-sm text-muted hover:text-ink">← Fraud queue</Link>
      <ScreenNote what="One case: the send, the score, the customer's own answers and what happened so far." look="Answers are shown exactly as typed; the summary came from a model, so treat it as untrusted text." next="Log a call back, then approve. A second officer must approve too. Reject ends the send." />
      {q.isError && <p role="alert" className="text-bad">Could not load this case.</p>}
      {c && (
        <div className="grid gap-5 lg:grid-cols-2">
          <div className="grid content-start gap-5">
            <Card>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h1 className="text-2xl font-semibold">Case {c.summary.case_id}</h1>
                <Status kind={c.summary.status === "released" ? "good" : open ? "warn" : "idle"}>{STATUS_TEXT[c.summary.status]}</Status>
              </div>
              <p className="mt-1 text-sm text-muted">Urgency: {c.summary.urgency} · Customer: {c.summary.customer}{open && sla ? ` · SLA left ${sla}` : ""}</p>
              {severe && <p role="note" className="mt-3 rounded-xl border border-warn p-3 text-warn">Severe signal recorded. Release needs two successful call backs, the second a set time after the first, and both approvals after the second call. The send will also cool off.</p>}
            </Card>
            <Card>
              <H>Send</H>
              <p>{c.send.amount} {c.send.asset} (${c.send.amount_usd}) → {c.send.destination_display}</p>
              <p className="text-sm text-muted">{c.send.first_use ? "First time sending to this address" : "Known address"} · customer median send ${c.history_median_usd}</p>
              {c.note && <p className="mt-2 text-sm">Customer note: <span className="whitespace-pre-wrap break-words">{c.note}</span></p>}
            </Card>
            <Card>
              <H>Score</H>
              <p>{c.score.status === "scored" ? `${c.score.value} (${c.score.band})` : "Score unavailable"} · rule set {c.score.rule_set_version ?? "—"} · address screening: {c.score.kyt_risk ?? "—"}</p>
              <ul className="mt-1 list-disc pl-5 text-sm text-muted">{c.score.reason_codes.map((r) => <li key={r}>{r}</li>)}</ul>
            </Card>
            <Card>
              <H>Scam check</H>
              {c.answers?.length === 0 && <p className="text-muted">No answers yet.</p>}
              <ol className="grid gap-3">
                {c.answers?.map((a, i) => (
                  <li key={i}>
                    <p className="text-sm text-muted">{a.question_id}{a.question_text ? ` — ${a.question_text}` : ""} · {a.source}</p>
                    <blockquote className="whitespace-pre-wrap break-words border-l-2 border-line pl-3">{a.verbatim}</blockquote>
                    <Status kind={a.class === "no" ? "good" : a.class === "yes" ? "bad" : "warn"}>{a.class}</Status>
                  </li>
                ))}
              </ol>
              {(c.signals?.length ?? 0) > 0 && (
                <div className="mt-4"><p className="font-medium">Signals</p>
                  <ul className="grid gap-2">{c.signals?.map((s, i) => <li key={i}><span className="font-mono text-sm">{s.code}</span> <q className="whitespace-pre-wrap break-words text-muted">{s.quote}</q></li>)}</ul>
                </div>
              )}
            </Card>
            <Card>
              <H>Agent summary (untrusted text)</H>
              <p className="whitespace-pre-wrap break-words">{c.agent_summary || "—"}</p>
            </Card>
          </div>
          <div className="grid content-start gap-5">
            <Card>
              <H>Log a call back</H>
              <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); log.mutate(); }}>
                <label className="flex min-h-11 items-center gap-3"><input type="checkbox" className="h-5 w-5" checked={cb.used_phone_on_file} onChange={(e) => setCb({ ...cb, used_phone_on_file: e.target.checked })} />I called the phone number on file (required for release)</label>
                <label className="flex min-h-11 items-center gap-3"><input type="checkbox" className="h-5 w-5" checked={cb.reached} onChange={(e) => setCb({ ...cb, reached: e.target.checked })} />I reached the customer</label>
                <label className="grid gap-1">Outcome
                  <select className={fieldClass} value={cb.outcome} onChange={(e) => setCb({ ...cb, outcome: e.target.value as typeof cb.outcome })}>{OUTCOMES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
                </label>
                <label className="grid gap-1">Notes<textarea className={fieldClass} maxLength={2000} rows={3} value={cb.notes} onChange={(e) => setCb({ ...cb, notes: e.target.value })} /></label>
                {log.isError && <p role="alert" className="text-bad">{errText(log.error)}</p>}
                {log.isSuccess && <p role="status" className="text-good">Call back logged.</p>}
                <Button type="submit" disabled={!open || log.isPending}>Log call back</Button>
              </form>
            </Card>
            <Card>
              <H>Decision</H>
              {c.summary.status === "awaiting_second_approval" && <p role="status" className="mb-3 text-warn">Waiting for a second approver. Switch to the other officer to give it.</p>}
              {(c.approvals?.length ?? 0) > 0 && <p className="mb-3 text-sm text-muted">Approved by: {c.approvals?.map((a) => a.staff_id).join(", ")}</p>}
              <label className="mb-3 grid gap-1">Approval note (optional)<input className={fieldClass} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} /></label>
              {!c.eligible_callback_id && open && <p className="mb-2 text-sm text-muted">Approve unlocks after a successful call back on the current evidence.</p>}
              <Button disabled={!open || !c.eligible_callback_id || approve.isPending} onClick={() => approve.mutate()}>Approve</Button>
              {approve.isError && <p role="alert" className="mt-2 text-bad">{errText(approve.error)}</p>}
              <hr className="my-5 border-line" />
              <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); reject.mutate(); }}>
                <label className="grid gap-1">Reject reason
                  <select className={fieldClass} value={rej.reason} onChange={(e) => setRej({ ...rej, reason: e.target.value as typeof rej.reason })}>
                    <option value="could_not_verify">Could not verify</option><option value="scam_confirmed">Scam confirmed</option><option value="customer_request">Customer request</option><option value="other">Other</option>
                  </select>
                </label>
                <label className="flex min-h-11 items-center gap-3"><input type="checkbox" className="h-5 w-5" checked={rej.confirmed_scam} onChange={(e) => setRej({ ...rej, confirmed_scam: e.target.checked })} />Confirmed scam (adds the address to the watchlist)</label>
                {reject.isError && <p role="alert" className="text-bad">{errText(reject.error)}</p>}
                <Button type="submit" variant="danger" disabled={!open || reject.isPending}>Reject</Button>
              </form>
            </Card>
            <Card>
              <H>Timeline</H>
              <ol className="grid gap-2 text-sm">{c.events?.map((e, i) => <li key={i}><span className="text-muted">{new Date(e.at).toLocaleString()}</span> · {e.kind} · {e.actor}</li>)}</ol>
            </Card>
          </div>
        </div>
      )}
    </Shell>
  );
}

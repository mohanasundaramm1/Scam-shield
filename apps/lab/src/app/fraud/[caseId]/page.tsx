"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { use, useState } from "react";
import { Shell } from "@/components/shell";
import { useCountdown } from "@/components/status-card";
import { CheckIcon } from "@/components/icons";
import { Button, Card, Chip, fieldClass, ScreenNote } from "@/components/ui";
import { api, ApiError, idempotencyKey, unwrap } from "@/lib/api";
import { ERROR_TEXT, OPEN_STATUSES, OUTCOMES, SEVERE, STATUS_TEXT } from "@/lib/cases";

const errText = (e: unknown) => (e instanceof ApiError ? ERROR_TEXT[e.code] ?? e.message : "Something went wrong.");
const H = ({ children }: { children: string }) => <h2 className="mb-3 text-lg font-semibold">{children}</h2>;
const Fact = ({ k, v }: { k: string; v: string }) => <div><dt className="eyebrow">{k}</dt><dd className="mono mt-0.5 break-all text-sm">{v}</dd></div>;
const BAND = { high: "bad", medium: "warn", low: "good" } as const;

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
  const done = { call: !!c?.eligible_callback_id, first: (c?.approvals?.length ?? 0) >= 1, second: c?.summary.status === "released" };
  const steps = [["Call the customer", done.call || done.first], ["First approval", done.first], ["Second officer approves", done.second]] as const;
  return (
    <Shell role="fraud_officer">
      <Link href="/fraud" className="mb-4 inline-flex items-center gap-1 text-sm text-muted hover:text-ink">← Fraud queue</Link>
      {q.isError && <p role="alert" className="text-bad">Could not load this case.</p>}
      {c && (
        <>
          <div className="mb-5 flex flex-wrap items-center gap-3">
            <h1 className="text-2xl font-semibold tracking-tight sm:text-3xl">Case {c.summary.case_id}</h1>
            <Chip kind={c.summary.status === "released" ? "good" : open ? "warn" : "idle"}>{STATUS_TEXT[c.summary.status]}</Chip>
            <Chip kind={c.summary.urgency === "security" ? "bad" : c.summary.urgency === "money" ? "warn" : "idle"}>{c.summary.urgency} urgency</Chip>
            {open && sla && <Chip kind="info">SLA left {sla}</Chip>}
          </div>
          <ScreenNote what="One case: the send, the score, the customer's own answers and what happened so far." look="Answers are shown exactly as typed; the summary came from a model, so treat it as untrusted text." next="Log a call back, then approve. A second officer must approve too. Reject ends the send." />
          {severe && <p role="note" className="mb-5 rounded-xl border border-warn/50 bg-warn/10 p-4 text-sm"><span className="font-medium text-warn">Severe signal recorded.</span> Release needs two successful call backs, the second a set time after the first, and both approvals after the second call. The send will also cool off.</p>}
          <div className="grid gap-5 lg:grid-cols-[1fr_400px] lg:items-start">
            <div className="grid content-start gap-5">
              <Card>
                <H>Send</H>
                <p className="mono text-3xl font-semibold">{c.send.amount} <span className="text-xl text-muted">{c.send.asset}</span></p>
                <p className="mono text-sm text-muted">${c.send.amount_usd} → {c.send.destination_display}</p>
                <dl className="mt-4 grid grid-cols-2 gap-4 border-t border-line pt-4 sm:grid-cols-3">
                  <Fact k="Customer" v={c.summary.customer} />
                  <Fact k="Address" v={c.send.first_use ? "First time" : "Known"} />
                  <Fact k="Customer median send" v={`$${c.history_median_usd}`} />
                </dl>
                {c.note && <p className="mt-3 text-sm">Customer note: <span className="whitespace-pre-wrap break-words">{c.note}</span></p>}
              </Card>
              <Card>
                <H>Score</H>
                <div className="flex items-center gap-4">
                  <p className="mono text-3xl font-semibold">{c.score.status === "scored" ? c.score.value : "—"}</p>
                  {c.score.status === "scored" ? <Chip kind={BAND[c.score.band as keyof typeof BAND] ?? "idle"}>{c.score.band}</Chip> : <span className="text-muted">Score unavailable</span>}
                  <p className="ml-auto text-right text-xs text-muted">rule set {c.score.rule_set_version ?? "—"}<br />address screening: {c.score.kyt_risk ?? "—"}</p>
                </div>
                {c.score.status === "scored" && <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-ink/10"><div className="h-full rounded-full bg-accent" style={{ width: `${Math.min(100, Number(c.score.value))}%` }} /></div>}
                <ul className="mt-3 flex flex-wrap gap-2">{c.score.reason_codes.map((r) => <li key={r}><Chip kind="idle">{r.replaceAll("_", " ")}</Chip></li>)}</ul>
              </Card>
              <Card>
                <H>Scam check</H>
                {c.answers?.length === 0 && <p className="text-muted">No answers yet.</p>}
                <ol className="grid gap-4">
                  {c.answers?.map((a, i) => (
                    <li key={i} className="rounded-xl border border-line p-4">
                      <div className="mb-2 flex items-start justify-between gap-3">
                        <p className="text-xs text-muted"><span className="font-medium text-ink">{a.question_id}</span>{a.question_text ? ` · ${a.question_text}` : ""} · {a.source}</p>
                        <Chip kind={a.class === "no" ? "good" : a.class === "yes" ? "bad" : "warn"}>{a.class}</Chip>
                      </div>
                      <blockquote className="whitespace-pre-wrap break-words border-l-2 border-accent pl-3">{a.verbatim}</blockquote>
                    </li>
                  ))}
                </ol>
                {(c.signals?.length ?? 0) > 0 && (
                  <div className="mt-5"><p className="mb-2 font-medium">Signals</p>
                    <ul className="grid gap-2">{c.signals?.map((s, i) => <li key={i} className="flex flex-wrap items-baseline gap-2"><Chip kind={SEVERE.has(s.code) ? "bad" : "warn"}>{s.code}</Chip><q className="whitespace-pre-wrap break-words text-sm text-muted">{s.quote}</q></li>)}</ul>
                  </div>
                )}
              </Card>
              <Card>
                <H>Agent summary (untrusted text)</H>
                <p className="whitespace-pre-wrap break-words text-sm">{c.agent_summary || "—"}</p>
              </Card>
              <Card>
                <H>Timeline</H>
                <ol className="grid gap-2 text-sm">{c.events?.map((e, i) => <li key={i} className="flex justify-between gap-3"><span>{e.kind.replaceAll("_", " ")} <span className="text-muted">· {e.actor}</span></span><span className="text-xs text-muted">{new Date(e.at).toLocaleString()}</span></li>)}</ol>
              </Card>
            </div>
            <div className="grid content-start gap-5 lg:sticky lg:top-24">
              <Card>
                <ol aria-label="Release steps" className="flex gap-2 text-xs">
                  {steps.map(([label, ok], i) => (
                    <li key={label} className={`flex flex-1 items-center gap-2 rounded-lg border px-2.5 py-2 ${ok ? "border-good/40 text-good" : "border-line text-muted"}`}>
                      <span aria-hidden className={`grid h-5 w-5 shrink-0 place-items-center rounded-full text-[10px] ${ok ? "bg-good text-white" : "bg-ink/10"}`}>{ok ? <CheckIcon size={12} /> : i + 1}</span>{label}
                    </li>
                  ))}
                </ol>
              </Card>
              <Card>
                <H>Log a call back</H>
                <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); log.mutate(); }}>
                  <label className="flex min-h-11 items-center gap-3"><input type="checkbox" className="h-5 w-5 accent-[var(--accent)]" checked={cb.used_phone_on_file} onChange={(e) => setCb({ ...cb, used_phone_on_file: e.target.checked })} />I called the phone number on file (required for release)</label>
                  <label className="flex min-h-11 items-center gap-3"><input type="checkbox" className="h-5 w-5 accent-[var(--accent)]" checked={cb.reached} onChange={(e) => setCb({ ...cb, reached: e.target.checked })} />I reached the customer</label>
                  <label className="grid gap-1 text-sm">Outcome
                    <select className={fieldClass} value={cb.outcome} onChange={(e) => setCb({ ...cb, outcome: e.target.value as typeof cb.outcome })}>{OUTCOMES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
                  </label>
                  <label className="grid gap-1 text-sm">Notes<textarea className={fieldClass} maxLength={2000} rows={3} value={cb.notes} onChange={(e) => setCb({ ...cb, notes: e.target.value })} /></label>
                  {log.isError && <p role="alert" className="text-bad">{errText(log.error)}</p>}
                  {log.isSuccess && <p role="status" className="text-good">Call back logged.</p>}
                  <Button type="submit" disabled={!open || log.isPending}>Log call back</Button>
                </form>
              </Card>
              <Card>
                <H>Decision</H>
                {c.summary.status === "awaiting_second_approval" && <p role="status" className="mb-3 rounded-lg bg-warn/10 p-3 text-sm text-warn">Waiting for a second approver. Switch to the other officer to give it.</p>}
                {(c.approvals?.length ?? 0) > 0 && <p className="mb-3 text-sm text-muted">Approved by: {c.approvals?.map((a) => a.staff_id).join(", ")}</p>}
                <label className="mb-3 grid gap-1 text-sm">Approval note (optional)<input className={fieldClass} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} /></label>
                {!c.eligible_callback_id && open && <p className="mb-2 text-sm text-muted">Approve unlocks after a successful call back on the current evidence.</p>}
                <Button className="w-full" disabled={!open || !c.eligible_callback_id || approve.isPending} onClick={() => approve.mutate()}>Approve</Button>
                {approve.isError && <p role="alert" className="mt-2 text-bad">{errText(approve.error)}</p>}
                <hr className="my-5 border-line" />
                <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); reject.mutate(); }}>
                  <label className="grid gap-1 text-sm">Reject reason
                    <select className={fieldClass} value={rej.reason} onChange={(e) => setRej({ ...rej, reason: e.target.value as typeof rej.reason })}>
                      <option value="could_not_verify">Could not verify</option><option value="scam_confirmed">Scam confirmed</option><option value="customer_request">Customer request</option><option value="other">Other</option>
                    </select>
                  </label>
                  <label className="flex min-h-11 items-center gap-3 text-sm"><input type="checkbox" className="h-5 w-5 accent-[var(--accent)]" checked={rej.confirmed_scam} onChange={(e) => setRej({ ...rej, confirmed_scam: e.target.checked })} />Confirmed scam (adds the address to the watchlist)</label>
                  {reject.isError && <p role="alert" className="text-bad">{errText(reject.error)}</p>}
                  <Button type="submit" variant="danger" disabled={!open || reject.isPending}>Reject</Button>
                </form>
              </Card>
            </div>
          </div>
        </>
      )}
    </Shell>
  );
}

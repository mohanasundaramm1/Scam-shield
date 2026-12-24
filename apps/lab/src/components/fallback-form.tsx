"use client";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, ApiError, idempotencyKey, unwrap, type Send } from "@/lib/api";
import { t, type Key, type Locale } from "@/lib/i18n";
import { Button, Card } from "./ui";

const QUESTIONS = [["q1_met_online", "f1"], ["q2_q4_pressure_returns_impersonation", "f2"], ["q5_q6_remote_access_or_coached", "f3"]] as const satisfies readonly (readonly [string, Key])[];
type Answers = Partial<Record<(typeof QUESTIONS)[number][0], boolean>>;

export function FallbackForm({ send, loc }: { send: Send; loc: Locale }) {
  const qc = useQueryClient();
  const [a, setA] = useState<Answers>({});
  const done = QUESTIONS.every(([k]) => a[k] !== undefined);
  const m = useMutation({
    mutationFn: async () =>
      unwrap(await api.POST("/v1/sends/{send_id}/scam-check/form", {
        params: { path: { send_id: send.send_id }, header: { "Idempotency-Key": idempotencyKey() } },
        body: { q1_met_online: !!a.q1_met_online, q2_q4_pressure_returns_impersonation: !!a.q2_q4_pressure_returns_impersonation, q5_q6_remote_access_or_coached: !!a.q5_q6_remote_access_or_coached, expected_revision: send.evidence_revision },
      })),
    onSuccess: (s) => qc.setQueryData(["send", send.send_id], s),
  });
  return (
    <Card>
      <h2 className="text-xl font-semibold">{t(loc, "formTitle")}</h2>
      <p className="mb-4 text-muted">{t(loc, "formSub")}</p>
      <form className="grid gap-5" onSubmit={(e) => { e.preventDefault(); if (done) m.mutate(); }}>
        {QUESTIONS.map(([key, text]) => (
          <fieldset key={key} className="grid gap-2">
            <legend className="mb-1">{t(loc, text)}</legend>
            <div className="flex gap-4">
              {[true, false].map((v) => (
                <label key={String(v)} className="flex min-h-11 items-center gap-2">
                  <input type="radio" name={key} className="h-5 w-5" checked={a[key] === v} onChange={() => setA({ ...a, [key]: v })} />
                  {t(loc, v ? "yes" : "no")}
                </label>
              ))}
            </div>
          </fieldset>
        ))}
        {m.isError && <p role="alert" className="text-bad">{m.error instanceof ApiError && m.error.status === 409 ? t(loc, "formConflict") : t(loc, "error")}</p>}
        <Button type="submit" disabled={!done || m.isPending}>{t(loc, "submitForm")}</Button>
      </form>
    </Card>
  );
}

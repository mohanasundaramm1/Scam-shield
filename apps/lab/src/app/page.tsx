"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Logo } from "@/components/logo";
import { Card, ScreenNote } from "@/components/ui";
import { ThemeToggle } from "@/components/theme-toggle";
import { api, idempotencyKey, setCsrf, unwrap } from "@/lib/api";
import { caseById } from "@/lib/scenario";
import { SITUATIONS, type Situation } from "@/lib/situations";
import { t } from "@/lib/i18n";

const STAFF = [
  { staff_id: "stf_officer_a", role: "fraud_officer", label: "officerA", home: "/fraud" },
  { staff_id: "stf_officer_b", role: "fraud_officer", label: "officerB", home: "/fraud" },
  { staff_id: "stf_admin", role: "lab_admin", label: "labAdmin", home: "/lab" },
] as const;

const TONE = { scam: ["Scam", "text-bad border-bad/40"], genuine: ["Genuine", "text-good border-good/40"], tricky: ["Tricky customer", "text-warn border-warn/40"] } as const;

export default function SignIn() {
  const router = useRouter();
  const qc = useQueryClient();
  const [mode, setMode] = useState<"play" | "auto">("play");
  const personas = useQuery({ queryKey: ["personas"], queryFn: async () => unwrap(await api.GET("/v1/lab/personas")).personas });
  const login = useMutation({
    mutationFn: async (body: { role: "customer" | "fraud_officer" | "lab_admin"; persona_id?: string; staff_id?: string; home: string }) => {
      const { home, ...req } = body;
      const me = unwrap(await api.POST("/v1/lab/login", { body: req }));
      setCsrf(me.csrf_token);
      qc.setQueryData(["me"], me);
      return home;
    },
    onSuccess: (home) => router.push(home),
  });
  /** Reset the lab to the case's starting state, sign in as its customer and make its send. */
  const play = useMutation({
    mutationFn: async ({ s, auto }: { s: Situation; auto: boolean }) => {
      const c = caseById(s.caseId)!;
      const admin = unwrap(await api.POST("/v1/lab/login", { body: { role: "lab_admin", staff_id: "stf_admin" } }));
      setCsrf(admin.csrf_token);
      unwrap(await api.POST("/v1/lab/scenarios/setup", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: { case_id: c.id } }));
      const me = unwrap(await api.POST("/v1/lab/login", { body: { role: "customer", persona_id: c.persona_id } }));
      setCsrf(me.csrf_token);
      const send = unwrap(await api.POST("/v1/sends", { params: { header: { "Idempotency-Key": idempotencyKey() } }, body: c.send }));
      window.sessionStorage.setItem(`route:${c.id}`, send.state);
      return { c, send, auto };
    },
    // A full page load so nothing cached from the admin session carries over to the customer.
    onSuccess: ({ c, send, auto }) => window.location.assign(`/send/${send.send_id}${auto ? `?scenario=${c.id}` : ""}`),
  });
  const busy = login.isPending || play.isPending;
  return (
    <>
      <div role="note" className="border-b border-warn/25 bg-warn/10 px-4 py-1 text-center text-xs font-medium text-warn">{t("en", "labBanner")}</div>
      <header className="border-b border-line">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 py-3">
          <span className="flex items-center gap-2 text-lg font-semibold tracking-tight"><Logo />Marai X <span className="text-sm font-normal text-muted">· Scam Shield test environment</span></span>
          <ThemeToggle />
        </div>
      </header>
      <main className="mx-auto max-w-6xl px-4 pb-16 pt-8">
        <h1 className="text-3xl font-semibold tracking-tight">{t("en", "pickRole")}</h1>
        <p className="mb-4 mt-1 max-w-3xl text-muted">{t("en", "pickRoleSub")}</p>
        <ScreenNote what="The sign-in of the Marai X test exchange. Nothing here moves real money." look="Situations are real eval cases: they set up the customer and the send for you." next="Customers go to their wallet and send. Officers go to the fraud queue. The admin goes to the lab panel." />
        {(login.isError || play.isError) && <p role="alert" className="mb-3 text-bad">{t("en", "error")}</p>}

        <div className="mb-3 flex flex-wrap items-end justify-between gap-3">
          <h2 className="text-sm font-medium uppercase tracking-wider text-muted">Situations to test</h2>
          <div role="group" aria-label="How to run a situation" className="inline-flex rounded-xl border border-line p-1 text-sm">
            {([["play", "I'll answer myself"], ["auto", "Autopilot types for me"]] as const).map(([k, label]) => (
              <button key={k} aria-pressed={mode === k} onClick={() => setMode(k)} className={`rounded-lg px-3 py-1.5 ${mode === k ? "bg-surface-2 text-ink" : "text-muted hover:text-ink"}`}>{label}</button>
            ))}
          </div>
        </div>
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {SITUATIONS.map((s) => (
            <li key={s.caseId}>
              <button aria-label={`Situation: ${s.title}`} disabled={busy} onClick={() => play.mutate({ s, auto: mode === "auto" })}
                className="glow card flex h-full w-full flex-col p-4 text-left disabled:opacity-60">
                <span className={`mb-3 w-fit rounded-full border px-2 py-0.5 text-[11px] ${TONE[s.tone][1]}`}>{TONE[s.tone][0]}</span>
                <span className="font-medium leading-snug">{s.title}</span>
                <span className="mt-1 text-sm text-muted">{s.who}</span>
                <span className="mt-2 text-sm">{s.story}</span>
                <span className="mt-auto pt-3 text-xs text-muted"><span className="font-medium text-agent">Watch: </span>{s.watch}</span>
              </button>
            </li>
          ))}
        </ul>

        <h2 className="mb-3 mt-10 text-sm font-medium uppercase tracking-wider text-muted">Or sign in as a customer and make your own send</h2>
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {personas.data?.map((p) => (
            <li key={p.persona_id}>
              <button className="glow card h-full w-full p-4 text-left" disabled={busy}
                onClick={() => login.mutate({ role: "customer", persona_id: p.persona_id, home: "/wallet" })}>
                <span className="flex items-center gap-3"><span aria-hidden className="grid h-8 w-8 place-items-center rounded-full bg-surface-2 text-sm">{p.name.slice(0, 1)}</span><span className="font-medium">{p.name}</span></span>
                <span className="mt-2 block text-sm text-muted">{p.story}</span>
                <span className="mono mt-2 block text-xs">{t("en", "balance")}: ${p.total_balance_usd} · {p.locale.toUpperCase()}</span>
              </button>
            </li>
          ))}
        </ul>

        <h2 className="mb-3 mt-10 text-sm font-medium uppercase tracking-wider text-muted">Marai X staff</h2>
        <ul className="grid gap-3 sm:grid-cols-3">
          {STAFF.map((s) => (
            <li key={s.staff_id}>
              <Card className="glow h-full !p-0">
                <button className="w-full p-4 text-left font-medium" disabled={busy} onClick={() => login.mutate({ role: s.role, staff_id: s.staff_id, home: s.home })}>{t("en", s.label)}</button>
              </Card>
            </li>
          ))}
        </ul>
        <p className="mt-10 text-sm text-muted">This is a test bench on test networks. It touches no real accounts and is not financial advice.</p>
      </main>
    </>
  );
}

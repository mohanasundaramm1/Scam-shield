"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { api, setCsrf, unwrap } from "@/lib/api";
import { t } from "@/lib/i18n";
import Link from "next/link";
import { Logo } from "@/components/logo";
import { Card, ScreenNote } from "@/components/ui";

const STAFF = [
  { staff_id: "stf_officer_a", role: "fraud_officer", label: "officerA", home: "/fraud" },
  { staff_id: "stf_officer_b", role: "fraud_officer", label: "officerB", home: "/fraud" },
  { staff_id: "stf_admin", role: "lab_admin", label: "labAdmin", home: "/lab" },
] as const;

export default function RolePicker() {
  const router = useRouter();
  const qc = useQueryClient();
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
  return (
    <>
      <div role="note" className="border-b border-warn/25 bg-warn/10 px-4 py-1.5 text-center text-xs font-medium tracking-wide text-warn">{t("en", "labBanner")}</div>
      <header className="mb-8 border-b border-line">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3">
          <Link href="/" className="flex items-center gap-2 font-semibold"><Logo />Scam Shield <span className="text-muted">Lab</span></Link>
          <Link href="/" className="text-sm text-muted hover:text-ink">← Back to overview</Link>
        </div>
      </header>
    <main className="mx-auto max-w-6xl px-4 pb-16">
      <h1 className="text-3xl font-semibold tracking-tight">{t("en", "pickRole")}</h1>
      <p className="mb-4 mt-1 text-muted">{t("en", "pickRoleSub")}</p>
      <ScreenNote what="The start page of the lab. Nothing here moves money." look="Each customer has a different story, balance and habits." next="Customers go to the send form. Officers go to the fraud queue. The admin goes to the lab panel." />
      {login.isError && <p role="alert" className="mb-3 text-bad">{t("en", "error")}</p>}
      <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-muted">{t("en", "customer")}</h2>
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {personas.data?.map((p) => (
          <li key={p.persona_id}>
            <button className="glow h-full w-full rounded-[20px] border border-line bg-surface p-5 text-left" disabled={login.isPending}
              onClick={() => login.mutate({ role: "customer", persona_id: p.persona_id, home: "/send" })}>
              <span className="flex items-center gap-3"><span aria-hidden className="grid h-9 w-9 place-items-center rounded-full bg-surface-2 text-sm">{p.name.slice(0, 1)}</span><span className="block text-lg font-medium">{p.name}</span></span>
              <span className="mt-3 block text-sm text-muted">{p.story}</span>
              <span className="mono mt-3 block text-sm">{t("en", "balance")}: ${p.total_balance_usd} · {p.locale.toUpperCase()}</span>
            </button>
          </li>
        ))}
      </ul>
      <h2 className="mb-3 mt-10 text-sm font-medium uppercase tracking-wider text-muted">Staff</h2>
      <ul className="grid gap-3 sm:grid-cols-3">
        {STAFF.map((s) => (
          <li key={s.staff_id}>
            <Card className="glow h-full !p-0">
              <button className="w-full p-5 text-left text-lg font-medium" disabled={login.isPending}
                onClick={() => login.mutate({ role: s.role, staff_id: s.staff_id, home: s.home })}>{t("en", s.label)}</button>
            </Card>
          </li>
        ))}
      </ul>
      <p className="mt-10 text-sm text-muted">This is a test bench. It is read-only with respect to real accounts and is not financial advice.</p>
    </main>
    </>
  );
}

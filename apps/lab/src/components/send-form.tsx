"use client";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, idempotencyKey, unwrap, type Me } from "@/lib/api";
import { addressLooksValid, networkOf } from "@/lib/address";
import { checkAmount, DECIMALS, usdEstimate, type Asset } from "@/lib/decimal";
import { t, type Key, type Locale } from "@/lib/i18n";
import { useNewDevice } from "@/lib/lab-flags";
import { MARKET, shortAmount } from "@/lib/market";
import { ChevronLeft, ClockIcon, Coin, ShieldIcon } from "./icons";
import { Button, fieldClass } from "./ui";

const ERR: Record<string, Key> = { empty: "errEmpty", format: "errFormat", precision: "errPrecision", zero: "errZero", over_balance: "errOver" };
const NETWORK_NAME = { "bitcoin-testnet": "Bitcoin testnet", "ethereum-sepolia": "Ethereum Sepolia" } as const;
const FEE: Record<Asset, string> = { BTC: "~$1.80", ETH: "~$0.90", USDC: "~$0.90" };

export function SendForm({ me, loc }: { me: Me; loc: Locale }) {
  const router = useRouter();
  const qc = useQueryClient();
  const newDevice = useNewDevice();
  const [step, setStep] = useState<"details" | "review">("details");
  const [asset, setAsset] = useState<Asset>("BTC");
  const [addr, setAddr] = useState("");
  const [amount, setAmount] = useState("");
  const [note, setNote] = useState("");
  const [touched, setTouched] = useState(false);
  useEffect(() => {
    const on = (e: Event) => setAddr((e as CustomEvent<string>).detail);
    window.addEventListener("lab:address", on);
    return () => window.removeEventListener("lab:address", on);
  }, []);

  const bal = me.balances?.find((b) => b.asset === asset);
  const balance = bal?.amount ?? "0";
  const amountState = checkAmount(amount, asset, balance);
  const addrOk = addressLooksValid(asset, addr.trim());
  const usd = bal && amountState === "ok" ? usdEstimate(amount, bal.amount, bal.usd) : null;
  const valid = amountState === "ok" && addrOk;

  const submit = useMutation({
    mutationFn: async () =>
      unwrap(await api.POST("/v1/sends", {
        params: { header: { "Idempotency-Key": idempotencyKey() } },
        body: { asset, network: networkOf(asset), destination_address: addr.trim(), amount, ...(note ? { note } : {}), ...(newDevice ? { lab_new_device: true } : {}) },
      })),
    onSuccess: (s) => { qc.invalidateQueries({ queryKey: ["sends"] }); router.push(`/send/${s.send_id}`); },
  });

  if (step === "review") {
    return (
      <section className="card p-5 sm:p-6">
        <button onClick={() => setStep("details")} className="mb-3 inline-flex items-center gap-1 text-sm text-muted hover:text-ink"><ChevronLeft size={16} />{t(loc, "edit")}</button>
        <h2 className="text-xl font-semibold">{t(loc, "reviewTitle")}</h2>
        <p className="mono mt-4 text-4xl font-semibold tracking-tight">{shortAmount(amount, 8)} <span className="text-2xl text-muted">{asset}</span></p>
        {usd && <p className="mono text-sm text-muted">≈ ${usd}</p>}
        <dl className="mt-5 divide-y divide-line rounded-xl border border-line text-sm">
          {([[t(loc, "to"), addr.trim()], [t(loc, "network"), NETWORK_NAME[networkOf(asset)]], [t(loc, "fee"), FEE[asset]], [t(loc, "eta"), t(loc, "etaValue")], ...(note ? [[t(loc, "note"), note]] : [])] as [string, string][]).map(([k, v]) => (
            <div key={k} className="flex items-start justify-between gap-4 px-4 py-3"><dt className="text-muted">{k}</dt><dd className={`min-w-0 break-all text-right ${k === t(loc, "to") ? "mono text-xs" : ""}`}>{v}</dd></div>
          ))}
        </dl>
        <div className="mt-4 flex gap-3 rounded-xl bg-accent/10 p-4 text-sm">
          <ShieldIcon className="mt-0.5 shrink-0 text-agent" />
          <p><span className="font-medium">Scam Shield</span><span className="block text-muted">{t(loc, "shieldReview")}</span></p>
        </div>
        {submit.isError && <p role="alert" className="mt-3 text-bad">{t(loc, "error")}</p>}
        <Button type="button" className="mt-5 w-full" disabled={submit.isPending} onClick={() => submit.mutate()}>{submit.isPending ? t(loc, "sending") : t(loc, "confirmSend")}</Button>
      </section>
    );
  }

  return (
    <section className="card p-5 sm:p-6">
      <div className="mb-5 flex items-center justify-between">
        <h2 className="text-xl font-semibold">{t(loc, "send")}</h2>
        <span className="eyebrow">{t(loc, "step1")}</span>
      </div>
      <form noValidate className="grid gap-5" onSubmit={(e) => { e.preventDefault(); setTouched(true); if (valid) setStep("review"); }}>
        <div className="grid grid-cols-3 gap-2" role="radiogroup" aria-label={t(loc, "asset")}>
          {(Object.keys(DECIMALS) as Asset[]).map((a) => (
            <button key={a} type="button" role="radio" aria-checked={asset === a} onClick={() => { setAsset(a); setAddr(""); setAmount(""); }}
              className={`flex items-center gap-2 rounded-xl border px-3 py-2.5 text-left ${asset === a ? "border-accent bg-accent/10" : "border-line hover:bg-surface-2"}`}>
              <Coin asset={a} size={28} /><span className="text-sm"><span className="block font-medium leading-tight">{a}</span><span className="hidden text-xs text-muted sm:block">{MARKET[a]!.name}</span></span>
            </button>
          ))}
        </div>

        <label className="grid gap-1.5">
          <span className="text-sm font-medium">{t(loc, "amount")}</span>
          <span className="flex items-center gap-3 rounded-xl border border-line-strong bg-surface-2 px-4 py-3 focus-within:border-accent">
            <input className="mono min-w-0 flex-1 bg-transparent text-3xl font-semibold outline-none placeholder:text-muted/50" placeholder="0" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value.trim())} aria-invalid={touched && amountState !== "ok"} />
            <span className="font-medium text-muted">{asset}</span>
            <button type="button" onClick={() => setAmount(balance)} className="rounded-full bg-accent/15 px-3 py-1 text-xs font-semibold text-agent">{t(loc, "max")}</button>
          </span>
          <span className="mono text-xs text-muted">{t(loc, "available")}: {shortAmount(balance, 8)} {asset}{usd ? ` · ${t(loc, "estimate")} $${usd}` : ""}</span>
          {touched && amountState !== "ok" && <span role="alert" className="text-sm text-bad">{t(loc, ERR[amountState] ?? "error")}</span>}
        </label>

        <label className="grid gap-1.5">
          <span className="flex items-center justify-between text-sm font-medium">{t(loc, "destination")}<span className="rounded-full bg-ink/5 px-2 py-0.5 text-xs font-normal text-muted">{NETWORK_NAME[networkOf(asset)]}</span></span>
          <input className={`${fieldClass} mono text-sm`} placeholder={asset === "BTC" ? "tb1q…" : "0x…"} value={addr} onChange={(e) => setAddr(e.target.value)} autoComplete="off" spellCheck={false} aria-invalid={touched && !addrOk} />
          {touched && !addrOk && <span role="alert" className="text-sm text-bad">{t(loc, "errAddr")}</span>}
        </label>

        <label className="grid gap-1.5">
          <span className="text-sm font-medium">{t(loc, "note")} <span className="font-normal text-muted">({t(loc, "optional")})</span></span>
          <input className={fieldClass} maxLength={140} value={note} onChange={(e) => setNote(e.target.value)} />
        </label>

        <p className="flex items-center gap-2 text-xs text-muted"><ClockIcon size={14} />{t(loc, "fee")} {FEE[asset]} · {t(loc, "eta")} {t(loc, "etaValue")}</p>
        {submit.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
        <Button type="submit">{t(loc, "review")}</Button>
      </form>
    </section>
  );
}

"use client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { api, idempotencyKey, unwrap, type Me } from "@/lib/api";
import { addressLooksValid, networkOf } from "@/lib/address";
import { checkAmount, DECIMALS, usdEstimate, type Asset } from "@/lib/decimal";
import { t, type Key, type Locale } from "@/lib/i18n";
import { Button, Card, fieldClass } from "./ui";

const ERR: Record<string, Key> = { empty: "errEmpty", format: "errFormat", precision: "errPrecision", zero: "errZero", over_balance: "errOver" };

export function SendForm({ me, loc }: { me: Me; loc: Locale }) {
  const router = useRouter();
  const qc = useQueryClient();
  const [asset, setAsset] = useState<Asset>("BTC");
  const [addr, setAddr] = useState("");
  const [amount, setAmount] = useState("");
  const [note, setNote] = useState("");
  const [newDevice, setNewDevice] = useState(false);
  const [touched, setTouched] = useState(false);
  const labAddrs = useQuery({ queryKey: ["lab-addresses"], queryFn: async () => unwrap(await api.GET("/v1/lab/addresses")).addresses });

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

  return (
    <Card>
      <h2 className="mb-1 text-xl font-semibold">{t(loc, "send")}</h2>
      <p className="mb-4 flex items-center gap-2 text-sm text-muted"><span aria-hidden className="h-2 w-2 rounded-full bg-good" />{t(loc, "shieldOn")}</p>
      <form noValidate className="grid gap-4" onSubmit={(e) => { e.preventDefault(); setTouched(true); if (valid) submit.mutate(); }}>
        <label className="grid gap-1">{t(loc, "asset")}
          <select className={fieldClass} value={asset} onChange={(e) => { setAsset(e.target.value as Asset); setAddr(""); setAmount(""); }}>
            {(Object.keys(DECIMALS) as Asset[]).map((a) => <option key={a}>{a}</option>)}
          </select>
        </label>
        <label className="grid gap-1">{t(loc, "destination")}
          <input className={fieldClass} value={addr} onChange={(e) => setAddr(e.target.value)} autoComplete="off" spellCheck={false} aria-invalid={touched && !addrOk} />
          {touched && !addrOk && <span role="alert" className="text-sm text-bad">{t(loc, "errAddr")}</span>}
        </label>
        <label className="grid gap-1 text-sm text-muted">{t(loc, "pickLabAddress")}
          <select className={fieldClass} value="" onChange={(e) => e.target.value && setAddr(e.target.value)}>
            <option value="" />
            {labAddrs.data?.filter((a) => a.network === networkOf(asset)).map((a) => <option key={a.address} value={a.address}>{a.label} ({a.kyt_risk})</option>)}
          </select>
        </label>
        <label className="grid gap-1">{t(loc, "amount")}
          <input className={fieldClass} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value.trim())} aria-invalid={touched && amountState !== "ok"} />
          <span className="text-sm text-muted">{t(loc, "available")}: {balance} {asset}{usd ? ` · ${t(loc, "estimate")} $${usd}` : ""}</span>
          {touched && amountState !== "ok" && <span role="alert" className="text-sm text-bad">{t(loc, ERR[amountState] ?? "error")}</span>}
        </label>
        <label className="grid gap-1">{t(loc, "note")}
          <input className={fieldClass} maxLength={140} value={note} onChange={(e) => setNote(e.target.value)} />
          <span className="text-sm text-muted">{t(loc, "noteHint")}</span>
        </label>
        <label className="flex items-center gap-3 text-sm text-muted">
          <input type="checkbox" className="h-5 w-5" checked={newDevice} onChange={(e) => setNewDevice(e.target.checked)} />{t(loc, "newDevice")}
        </label>
        {submit.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
        <Button type="submit" disabled={submit.isPending}>{submit.isPending ? t(loc, "sending") : t(loc, "submit")}</Button>
      </form>
    </Card>
  );
}

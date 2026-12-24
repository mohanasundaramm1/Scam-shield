"use client";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Shell } from "@/components/shell";
import { SendForm } from "@/components/send-form";
import { Card, ScreenNote, Status } from "@/components/ui";
import { api, unwrap } from "@/lib/api";
import { localeOf, useMe } from "@/lib/hooks";
import { t } from "@/lib/i18n";

export default function SendPage() {
  const me = useMe();
  const loc = localeOf(me.data);
  const sends = useQuery({ queryKey: ["sends"], enabled: !!me.data, queryFn: async () => unwrap(await api.GET("/v1/sends")).sends });
  return (
    <Shell>
      {me.data && (
        <>
          <h1 className="text-3xl font-semibold">{t(loc, "send")}</h1>
          <ScreenNote what="The customer's send screen, as the real product would show it." look="Try a lab address to see a hold, a warning or a block." next="The send status page, with the safety-check chat if the send is held." />
          <div className="grid gap-5 lg:grid-cols-[1fr_1.2fr]">
            <div className="grid content-start gap-5">
              <Card>
                <h2 className="mb-2 text-lg font-semibold">{t(loc, "balance")}</h2>
                <ul className="grid gap-1">
                  {me.data.balances?.map((b) => <li key={b.asset} className="flex justify-between"><span>{b.asset}</span><span>{b.amount} <span className="text-muted">(${b.usd})</span></span></li>)}
                </ul>
              </Card>
              <Card>
                <h2 className="mb-2 text-lg font-semibold">{t(loc, "recentSends")}</h2>
                {sends.data?.length === 0 && <p className="text-muted">{t(loc, "noSends")}</p>}
                <ul className="grid gap-2">
                  {sends.data?.map((s) => (
                    <li key={s.send_id}>
                      <Link className="flex items-center justify-between gap-2 rounded-xl border border-line p-3 hover:border-agent/50" href={`/send/${s.send_id}`}>
                        <span>{s.amount} {s.asset} → {s.destination_display}</span>
                        <Status kind={s.state === "confirmed" ? "good" : s.state === "blocked" || s.state === "failed" ? "bad" : s.state === "cancelled" ? "idle" : "warn"}>{s.state.replaceAll("_", " ")}</Status>
                      </Link>
                    </li>
                  ))}
                </ul>
              </Card>
            </div>
            <SendForm me={me.data} loc={loc} />
          </div>
        </>
      )}
    </Shell>
  );
}

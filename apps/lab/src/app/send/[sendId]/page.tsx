"use client";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, use } from "react";
import { Autopilot } from "@/components/autopilot";
import { Chat } from "@/components/chat";
import { FallbackForm } from "@/components/fallback-form";
import { Shell } from "@/components/shell";
import { Details, StatusCard, Timeline } from "@/components/status-card";
import { ChevronLeft } from "@/components/icons";
import { Chip } from "@/components/ui";
import { shortAmount } from "@/lib/market";
import { plainState } from "@/lib/send-state";
import { api, idempotencyKey, unwrap } from "@/lib/api";
import { localeOf, useMe, useSend } from "@/lib/hooks";
import { t } from "@/lib/i18n";

const CHAT_STATES = new Set(["held_for_check", "paused_scam_check", "awaiting_callback"]);

function ScenarioPanel({ send }: { send: import("@/lib/api").Send }) {
  const id = useSearchParams().get("scenario");
  return id ? <Autopilot caseId={id} send={send} /> : null;
}

export default function SendStatus({ params }: { params: Promise<{ sendId: string }> }) {
  const { sendId } = use(params);
  const me = useMe();
  const loc = localeOf(me.data);
  const send = useSend(sendId);
  const qc = useQueryClient();
  const cancel = useMutation({
    mutationFn: async () => unwrap(await api.POST("/v1/sends/{send_id}/cancel", { params: { path: { send_id: sendId }, header: { "Idempotency-Key": idempotencyKey() } } })),
    onSuccess: (s) => qc.setQueryData(["send", sendId], s),
  });
  const s = send.data;
  return (
    <Shell>
      <Link href="/wallet" className="mb-4 inline-flex items-center gap-1 text-sm text-muted hover:text-ink"><ChevronLeft size={16} />{t(loc, "backToSend")}</Link>
      {send.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
      {s && (
        <>
          <h1 className="mb-5 flex flex-wrap items-center gap-3 text-2xl font-semibold tracking-tight sm:text-3xl">
            {loc === "es" ? "Enviar" : "Send"} <span className="mono">{shortAmount(s.amount, 8)} {s.asset}</span>
            <Chip kind={plainState(s.state, loc).kind}>{plainState(s.state, loc).text}</Chip>
          </h1>
          <div className="grid gap-5 lg:grid-cols-[1fr_420px] lg:items-start">
            <StatusCard send={s} loc={loc} phoneLast4={me.data?.phone_last4} cancelling={cancel.isPending} onCancel={() => cancel.mutate()} />
            {s.thread_id && (CHAT_STATES.has(s.state) || s.check_status === "completed" || s.check_status === "escalated") && (
              <div className="lg:col-start-2 lg:row-span-4 lg:row-start-1">
                <Chat threadId={s.thread_id} loc={loc} active={CHAT_STATES.has(s.state) && (s.check_status === "active" || s.check_status === "escalated")} />
              </div>
            )}
            {cancel.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
            {s.state === "fallback_form" && <FallbackForm send={s} loc={loc} />}
            <Suspense><ScenarioPanel send={s} /></Suspense>
            <Timeline send={s} loc={loc} />
            <Details send={s} loc={loc} />
          </div>
        </>
      )}
    </Shell>
  );
}

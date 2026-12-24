"use client";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, use } from "react";
import { Autopilot } from "@/components/autopilot";
import { Chat } from "@/components/chat";
import { FallbackForm } from "@/components/fallback-form";
import { Shell } from "@/components/shell";
import { StatusCard } from "@/components/status-card";
import { ScreenNote } from "@/components/ui";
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
      <Link href="/send" className="text-sm text-muted hover:text-ink">← {t(loc, "backToSend")}</Link>
      <ScreenNote what="Where the customer follows one send." look="The card follows the server; the chat appears while a check is open." next="Confirmed, cancelled, blocked or failed. Cancel is always there before signing." />
      {send.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
      {s && (
        <div className="grid gap-5 lg:grid-cols-2">
          <div className="grid content-start gap-5">
            <StatusCard send={s} loc={loc} phoneLast4={me.data?.phone_last4} cancelling={cancel.isPending} onCancel={() => cancel.mutate()} />
            {cancel.isError && <p role="alert" className="text-bad">{t(loc, "error")}</p>}
            {s.state === "fallback_form" && <FallbackForm send={s} loc={loc} />}
            <Suspense><ScenarioPanel send={s} /></Suspense>
          </div>
          {s.thread_id && (CHAT_STATES.has(s.state) || s.check_status === "completed" || s.check_status === "escalated") && (
            <Chat threadId={s.thread_id} loc={loc} active={CHAT_STATES.has(s.state) && (s.check_status === "active" || s.check_status === "escalated")} />
          )}
        </div>
      )}
    </Shell>
  );
}

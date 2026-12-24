import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Message, Send } from "@/lib/api";
import { Chat } from "./chat";
import { StatusCard, canCancel } from "./status-card";

const send = (over: Partial<Send>): Send => ({
  send_id: "snd_1", state: "held_for_check", asset: "BTC", network: "bitcoin-testnet", amount: "0.1", amount_usd: "5000.00",
  destination_ref: "d", destination_display: "tb1qrf…9ngwu", first_use: true, band: "high", explanations: [], thread_id: "thr_1",
  cooling_off_until: null, created_at: "2026-11-27T12:00:00Z", updated_at: "2026-11-27T12:00:00Z", warning_required: false,
  check_status: "active", evidence_revision: 0, reservation_status: "held", processing_delayed: false, ...over,
} as Send);

describe("status card", () => {
  const states = ["scoring", "held_for_check", "paused_scam_check", "fallback_form", "awaiting_callback", "cooling_off", "queued", "signing", "submitted", "confirmed", "blocked", "failed", "cancelled"] as const;
  it.each(states)("renders %s with a title", (st) => {
    render(<StatusCard send={send({ state: st, cooling_off_until: "2030-01-01T00:00:00Z" })} loc="en" phoneLast4="4321" onCancel={() => {}} cancelling={false} />);
    expect(screen.getByText(/tb1qrf/)).toBeInTheDocument();
    expect(document.querySelector("[aria-live=polite]")?.textContent?.length).toBeGreaterThan(3);
  });
  it("offers cancel in every pre-signing state and never after", () => {
    for (const st of states) expect(canCancel(send({ state: st }))).toBe(!["signing", "submitted", "confirmed", "blocked", "failed", "cancelled"].includes(st));
  });
  it("shows the phone's last four digits while waiting for the call", () => {
    render(<StatusCard send={send({ state: "awaiting_callback" })} loc="en" phoneLast4="4321" onCancel={() => {}} cancelling={false} />);
    expect(screen.getByText(/4321/)).toBeInTheDocument();
  });
  it("shows explanation sentences only when a warning is required, and speaks Spanish", () => {
    render(<StatusCard send={send({ state: "queued", warning_required: true, explanations: ["New address."] })} loc="es" onCancel={() => {}} cancelling={false} />);
    expect(screen.getByText("New address.")).toBeInTheDocument();
    expect(screen.getByText("Atención")).toBeInTheDocument();
  });
});

describe("chat", () => {
  it("renders hostile text as text, never as markup", () => {
    const evil = `<img src=x onerror="alert(1)"><script>alert(2)</script>`;
    const msgs: Message[] = [
      { message_id: "m1", thread_id: "thr_1", role: "agent", text: "Q?", created_at: "2026-11-27T12:00:00Z", sequence: 1, question_id: "Q1", quick_replies: ["Yes", "No"] },
      { message_id: "m2", thread_id: "thr_1", role: "customer", text: evil, created_at: "2026-11-27T12:00:01Z", sequence: 2, question_id: "Q1" },
    ];
    vi.stubGlobal("EventSource", class { addEventListener() {} close() {} });
    const qc = new QueryClient();
    qc.setQueryData(["messages", "thr_1"], msgs);
    const { container } = render(<QueryClientProvider client={qc}><Chat threadId="thr_1" loc="en" active /></QueryClientProvider>);
    expect(container.querySelector("img, script")).toBeNull();
    expect(screen.getByText(evil, { exact: false })).toBeInTheDocument();
    expect(container.querySelector("[role=log][aria-live=polite]")).not.toBeNull();
  });
  it("only accepts an answer after a question, and caps at 500 characters", () => {
    vi.stubGlobal("EventSource", class { addEventListener() {} close() {} });
    const qc = new QueryClient();
    qc.setQueryData(["messages", "thr_1"], [{ message_id: "m1", thread_id: "thr_1", role: "agent", text: "Q?", created_at: "2026-11-27T12:00:00Z", sequence: 1, question_id: "Q1", quick_replies: ["Yes", "No"] }]);
    render(<QueryClientProvider client={qc}><Chat threadId="thr_1" loc="en" active /></QueryClientProvider>);
    expect(screen.getByRole("button", { name: "Yes" })).toBeInTheDocument();
    expect(screen.getByLabelText("Your answer")).toHaveAttribute("maxlength", "500");
  });
});

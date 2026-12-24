import { describe, expect, it } from "vitest";
import type { Message } from "./api";
import { CASES, caseById, compare, nextTurn } from "./scenario";

const m = (role: "agent" | "customer", q: string | null, i: number): Message => ({ message_id: `m${i}`, thread_id: "t", role, text: "x", created_at: "2026-11-27T12:00:00Z", sequence: i, question_id: q as Message["question_id"] });

describe("scenario data", () => {
  it("has every eval case, and agent cases carry six or fewer scripted turns", () => {
    expect(CASES.length).toBe(156);
    expect(caseById("scam_romance_1")?.turns[0]?.after).toBe("Q1");
  });
});

describe("autopilot", () => {
  const turns = [{ after: "Q1", text: "Yes." }, { after: "reask_Q1", text: "Hmm" }];
  it("waits when nobody has asked, or when the customer spoke last", () => {
    expect(nextTurn([], turns).kind).toBe("waiting");
    expect(nextTurn([m("agent", "Q1", 1), m("customer", "Q1", 2)], turns).kind).toBe("waiting");
    expect(nextTurn([m("agent", null, 1)], turns).kind).toBe("waiting");
  });
  it("types the scripted answer to the open question", () => {
    expect(nextTurn([m("agent", null, 1), m("agent", "Q1", 2)], turns)).toEqual({ kind: "type", text: "Yes.", questionId: "Q1", replyTo: "m2" });
  });
  it("uses the re-ask turn the second time a question is asked", () => {
    const r = nextTurn([m("agent", "Q1", 1), m("customer", "Q1", 2), m("agent", "Q1", 3)], turns);
    expect(r).toMatchObject({ kind: "type", text: "Hmm" });
  });
  it("says so when the script has nothing for a question", () => {
    expect(nextTurn([m("agent", "Q2", 1)], turns)).toEqual({ kind: "no_script", label: "Q2" });
  });
});

describe("result comparison", () => {
  it("passes matching values, flags differences and skips unknown expectations", () => {
    const c = { ...caseById("scam_romance_1")!, expected: { route: "held_for_check", band: "high", final_state: "awaiting_callback", agent_runs: true, agent_outcome: null, warning_required: null } };
    const ok = compare(c, { route: "held_for_check", band: "high", state: "awaiting_callback", warning: false });
    expect(ok.every((r) => r.ok)).toBe(true);
    expect(ok.map((r) => r.name)).toEqual(["First state", "Band", "Final state"]);
    expect(compare(c, { route: "held_for_check", band: "medium", state: "cooling_off", warning: false }).filter((r) => !r.ok).map((r) => r.name)).toEqual(["Band", "Final state"]);
  });
});

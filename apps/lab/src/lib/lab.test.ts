import { describe, expect, it } from "vitest";
import { diffLines, killSwitchOn, metrics, sendsSeen, type LabEvent } from "./lab";

const ev = (type: string, data: Record<string, unknown> = {}, send_id = "snd_1"): LabEvent => ({ seq: 1, type, send_id, data });
const st = (to: string, actor = "system") => ev("transfers.send_state.v1", { to, actor });

describe("metrics", () => {
  it("counts holds, cancellations, handoffs, fallbacks and releases by rules only", () => {
    const m = metrics([st("held_for_check"), st("held_for_check"), st("cancelled", "customer"), st("fallback_form"), st("queued", "rules"), st("queued", "staff"), ev("agent.handoff.v1"), st("blocked")]);
    expect(m).toEqual({ holds: 2, cancellations: 1, handoffs: 1, releasedByRules: 1, fallbacks: 1, blocked: 1 });
  });
});

describe("kill switch", () => {
  it("follows the last announcement for the scam shield scope", () => {
    expect(killSwitchOn([])).toBe(false);
    const on = ev("killswitch.changed.v1", { scope: "scam_shield", paused: true });
    const off = ev("killswitch.changed.v1", { scope: "scam_shield", paused: false });
    expect(killSwitchOn([on])).toBe(true);
    expect(killSwitchOn([on, off])).toBe(false);
    expect(killSwitchOn([on, ev("killswitch.changed.v1", { scope: "all_agents", paused: false })])).toBe(true);
  });
});

describe("sends seen", () => {
  it("lists each send once, newest first", () => {
    expect(sendsSeen([ev("a", {}, "snd_1"), ev("a", {}, "snd_2"), ev("a", {}, "snd_1"), ev("a", {}, "")])).toEqual(["snd_2", "snd_1"]);
  });
});

describe("diff", () => {
  it("marks added and removed lines and keeps the rest", () => {
    const d = diffLines("a\nb\nc", "a\nB\nc\nd");
    expect(d.filter((l) => l.kind === "del").map((l) => l.text)).toEqual(["b"]);
    expect(d.filter((l) => l.kind === "add").map((l) => l.text)).toEqual(["B", "d"]);
    expect(d.filter((l) => l.kind === "same").map((l) => l.text)).toEqual(["a", "c"]);
    expect(diffLines("x", "x").every((l) => l.kind === "same")).toBe(true);
  });
});

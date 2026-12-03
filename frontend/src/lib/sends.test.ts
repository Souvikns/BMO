import { describe, expect, it } from "vitest";
import type {
  ProposalView,
  SendView,
} from "../../bindings/github.com/Souvikns/BMO/internal/app/models";
import { ActionKind } from "../../bindings/github.com/Souvikns/BMO/internal/proposal/models";
import { decisionLabel, inFlight, secondsLeft, sendLabel } from "./sends";

const send = (state: string): SendView => ({
  id: 1,
  proposalId: 1,
  action: { kind: ActionKind.ActLabel, reason: "r" },
  state,
  sendAt: "2026-12-02T09:00:10Z",
  sentAt: "",
  error: "",
});

const proposal = (p: Partial<ProposalView>): ProposalView => ({
  id: 1,
  action: { kind: ActionKind.ActLabel, reason: "r" },
  edited: null,
  decision: "approved",
  sendable: true,
  send: null,
  ...p,
});

describe("secondsLeft", () => {
  it("counts down to the send and stops at zero", () => {
    expect(secondsLeft("2026-12-02T09:00:10Z", new Date("2026-12-02T09:00:00.500Z"))).toBe(10);
    expect(secondsLeft("2026-12-02T09:00:10Z", new Date("2026-12-02T09:00:30Z"))).toBe(0);
  });
});

describe("inFlight", () => {
  it("is true once a send can only be undone", () => {
    expect(["sending", "sent", "undoing"].map((s) => inFlight(send(s)))).toEqual([
      true,
      true,
      true,
    ]);
    expect(["queued", "failed", "stale", "undone"].map((s) => inFlight(send(s)))).toEqual([
      false,
      false,
      false,
      false,
    ]);
    expect(inFlight(null)).toBe(false);
  });
});

describe("decisionLabel", () => {
  it("follows the send once there is one", () => {
    expect(decisionLabel(proposal({ send: send("queued") }), false)).toBe("sending soon");
    expect(decisionLabel(proposal({ send: send("sent") }), false)).toBe("sent");
    expect(decisionLabel(proposal({ send: send("sent") }), true)).toBe("sent · dry run");
  });
  it("says which kinds BMO doesn't send", () => {
    expect(
      decisionLabel(
        proposal({ sendable: false, action: { kind: ActionKind.ActNote, reason: "r" } }),
        false,
      ),
    ).toBe("noted");
    expect(
      decisionLabel(
        proposal({ sendable: false, action: { kind: ActionKind.ActAssign, reason: "r" } }),
        false,
      ),
    ).toBe("approved · BMO doesn't send this yet");
  });
  it("shows plain decisions as they are", () => {
    expect(decisionLabel(proposal({ decision: "rejected" }), false)).toBe("rejected");
  });
});

describe("sendLabel", () => {
  it("explains a stale send", () => {
    expect(sendLabel("stale", false)).toBe("not sent · thread changed");
  });
});

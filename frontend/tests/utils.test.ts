import { describe, expect, it } from "vitest";
import { formatDuration, statusColor } from "../lib/utils";

describe("formatDuration", () => {
  it("formats milliseconds, seconds, and minutes accurately", () => {
    expect(formatDuration(undefined)).toBe("—");
    expect(formatDuration(null)).toBe("—");
    expect(formatDuration(450)).toBe("450ms");
    expect(formatDuration(2500)).toBe("2.50s");
    expect(formatDuration(125000)).toBe("2m 5s");
  });
});

describe("statusColor", () => {
  it("returns distinct semantic classes for job and worker states", () => {
    expect(statusColor("completed")).toContain("emerald");
    expect(statusColor("running")).toContain("blue");
    expect(statusColor("retrying")).toContain("amber");
    expect(statusColor("dead_letter")).toContain("rose");
  });
});

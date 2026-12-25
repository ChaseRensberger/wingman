import { expect, test } from "bun:test";

import { sessionsProject } from "./navigation";

test("keeps the selected project when switching from Sessions to Agents and back", () => {
  const selected = sessionsProject("/sessions", "project-a");
  const away = sessionsProject("/agents", undefined, selected);
  expect(away).toBe("project-a");
  expect(sessionsProject("/sessions", away, away)).toBe("project-a");
});

test("remembers No project but clears the previous choice for All projects", () => {
  const selected = sessionsProject("/sessions/", "none", "project-a");
  expect(sessionsProject("/agents", undefined, selected)).toBe("none");
  const all = sessionsProject("/sessions", undefined, selected);
  expect(all).toBeUndefined();
  expect(sessionsProject("/agents", undefined, all)).toBeUndefined();
});

test("updates the filter from the Sessions URL but not a draft session project", () => {
  expect(sessionsProject("/sessions", "project-b", "project-a")).toBe("project-b");
  expect(sessionsProject("/sessions/new", "project-b", "project-a")).toBe("project-a");
  expect(sessionsProject("/sessions", 42, "project-a")).toBeUndefined();
});

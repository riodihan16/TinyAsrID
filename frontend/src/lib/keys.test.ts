import { describe, expect, it } from "vitest";
import {
  DEFAULT_HOTKEY,
  hotkeyDisplay,
  hotkeyParts,
  isModifierEvent,
  keyFromEvent,
  modifiersFromEvent,
  normalizeHotkey,
  sameHotkey,
} from "./keys";
import { formatBytes, formatDuration, languageLabel, levelFromRms } from "./utils";

function keyEvent(init: Partial<KeyboardEvent>): KeyboardEvent {
  return init as KeyboardEvent;
}

describe("hotkey display", () => {
  it("renders the documented default", () => {
    expect(hotkeyDisplay(DEFAULT_HOTKEY)).toBe("Ctrl + Space");
    expect(hotkeyParts(DEFAULT_HOTKEY)).toEqual(["Ctrl", "Space"]);
  });

  it("renders modifier combinations in canonical Ctrl, Alt, Shift, Win order", () => {
    expect(hotkeyDisplay({ modifiers: ["SHIFT", "CTRL"], key: "D" })).toBe("Ctrl + Shift + D");
    expect(hotkeyDisplay({ modifiers: ["SHIFT", "ALT"], key: "A" })).toBe("Alt + Shift + A");
    expect(hotkeyDisplay({ modifiers: ["WIN", "ALT", "CTRL"], key: "F12" })).toBe("Ctrl + Alt + Win + F12");
  });

  it("renders friendly names for special keys", () => {
    expect(hotkeyDisplay({ modifiers: ["CTRL"], key: "PAGEUP" })).toBe("Ctrl + Page Up");
    expect(hotkeyDisplay({ modifiers: ["CTRL"], key: "PAGEDOWN" })).toBe("Ctrl + Page Down");
    expect(hotkeyDisplay({ modifiers: ["CTRL"], key: "LEFT" })).toBe("Ctrl + ←");
    expect(hotkeyDisplay({ modifiers: ["CTRL"], key: "SPACE" })).toBe("Ctrl + Space");
  });

  it("normalizes duplicate and unordered modifiers", () => {
    expect(normalizeHotkey(["WIN", "CTRL", "WIN", "ALT"], "f8")).toEqual({
      modifiers: ["CTRL", "ALT", "WIN"],
      key: "f8",
    });
  });

  it("compares hotkeys by display value", () => {
    expect(sameHotkey({ modifiers: ["SHIFT", "CTRL"], key: "D" }, { modifiers: ["CTRL", "SHIFT"], key: "D" })).toBe(true);
    expect(sameHotkey(DEFAULT_HOTKEY, { modifiers: ["ALT"], key: "SPACE" })).toBe(false);
  });
});

describe("keyboard event mapping", () => {
  it("maps modifiers", () => {
    expect(modifiersFromEvent(keyEvent({ ctrlKey: true, shiftKey: true }))).toEqual(["CTRL", "SHIFT"]);
    expect(modifiersFromEvent(keyEvent({ altKey: true, metaKey: true }))).toEqual(["ALT", "WIN"]);
    expect(modifiersFromEvent(keyEvent({}))).toEqual([]);
  });

  it("detects modifier-only key presses", () => {
    expect(isModifierEvent(keyEvent({ key: "Control", code: "ControlLeft" }))).toBe(true);
    expect(isModifierEvent(keyEvent({ key: "Shift", code: "ShiftRight" }))).toBe(true);
    expect(isModifierEvent(keyEvent({ key: "Meta", code: "MetaLeft" }))).toBe(true);
    expect(isModifierEvent(keyEvent({ key: "a", code: "KeyA" }))).toBe(false);
  });

  it("maps regular keys from event.code", () => {
    expect(keyFromEvent(keyEvent({ code: "KeyD", key: "d" }))).toBe("D");
    expect(keyFromEvent(keyEvent({ code: "Digit7", key: "7" }))).toBe("7");
    expect(keyFromEvent(keyEvent({ code: "F1", key: "F1" }))).toBe("F1");
    expect(keyFromEvent(keyEvent({ code: "F24", key: "F24" }))).toBe("F24");
    expect(keyFromEvent(keyEvent({ code: "Space", key: " " }))).toBe("SPACE");
    expect(keyFromEvent(keyEvent({ code: "Tab", key: "Tab" }))).toBe("TAB");
    expect(keyFromEvent(keyEvent({ code: "Insert", key: "Insert" }))).toBe("INSERT");
    expect(keyFromEvent(keyEvent({ code: "Home", key: "Home" }))).toBe("HOME");
    expect(keyFromEvent(keyEvent({ code: "End", key: "End" }))).toBe("END");
    expect(keyFromEvent(keyEvent({ code: "PageUp", key: "PageUp" }))).toBe("PAGEUP");
    expect(keyFromEvent(keyEvent({ code: "PageDown", key: "PageDown" }))).toBe("PAGEDOWN");
    expect(keyFromEvent(keyEvent({ code: "ArrowUp", key: "ArrowUp" }))).toBe("UP");
    expect(keyFromEvent(keyEvent({ code: "ArrowDown", key: "ArrowDown" }))).toBe("DOWN");
    expect(keyFromEvent(keyEvent({ code: "ArrowLeft", key: "ArrowLeft" }))).toBe("LEFT");
    expect(keyFromEvent(keyEvent({ code: "ArrowRight", key: "ArrowRight" }))).toBe("RIGHT");
  });

  it("falls back to event.key when event.code is empty", () => {
    expect(keyFromEvent(keyEvent({ code: "", key: "a" }))).toBe("A");
    expect(keyFromEvent(keyEvent({ code: "", key: "9" }))).toBe("9");
    expect(keyFromEvent(keyEvent({ code: "", key: "F9" }))).toBe("F9");
    expect(keyFromEvent(keyEvent({ code: "", key: " " }))).toBe("SPACE");
  });

  it("rejects F25 and unmapped keys", () => {
    expect(keyFromEvent(keyEvent({ code: "F25", key: "F25" }))).toBeNull();
    expect(keyFromEvent(keyEvent({ code: "Quote", key: "'" }))).toBeNull();
  });
});

describe("formatting helpers", () => {
  it("clamps RMS level to [0, 1]", () => {
    expect(levelFromRms(0)).toBe(0);
    expect(levelFromRms(-1)).toBe(0);
    expect(levelFromRms(0.1)).toBeCloseTo(0.75, 5);
    expect(levelFromRms(1)).toBe(1);
  });

  it("formats bytes and durations", () => {
    expect(formatBytes(0)).toBe("0 MB");
    expect(formatBytes(33_959_423)).toBe("32,4 MB");
    expect(formatDuration(111)).toBe("111 ms");
    expect(formatDuration(2350)).toBe("2,4 dtk");
  });

  it("labels supported languages", () => {
    expect(languageLabel("id")).toBe("Bahasa Indonesia");
    expect(languageLabel("ms")).toBe("Bahasa Melayu");
    expect(languageLabel("xx")).toBe("xx");
  });
});

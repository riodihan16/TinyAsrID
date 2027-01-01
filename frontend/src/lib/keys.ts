import type { Hotkey } from "@/types";

export const MODIFIER_ORDER = ["CTRL", "ALT", "SHIFT", "WIN"] as const;
export const MODIFIER_LABELS: Record<string, string> = {
  CTRL: "Ctrl",
  ALT: "Alt",
  SHIFT: "Shift",
  WIN: "Win",
};
export const DEFAULT_HOTKEY: Hotkey = { modifiers: ["CTRL"], key: "SPACE" };

const KEY_LABELS: Record<string, string> = {
  SPACE: "Space",
  TAB: "Tab",
  ENTER: "Enter",
  ESCAPE: "Esc",
  BACKSPACE: "Backspace",
  INSERT: "Insert",
  DELETE: "Delete",
  HOME: "Home",
  END: "End",
  PAGEUP: "Page Up",
  PAGEDOWN: "Page Down",
  UP: "↑",
  DOWN: "↓",
  LEFT: "←",
  RIGHT: "→",
};

export function keyLabel(key: string): string {
  return KEY_LABELS[key] ?? key;
}

export function hotkeyParts(hk: Hotkey): string[] {
  const mods = MODIFIER_ORDER.filter((m) => hk.modifiers.includes(m)).map((m) => MODIFIER_LABELS[m]);
  return [...mods, keyLabel(hk.key)];
}

export function hotkeyDisplay(hk: Hotkey): string {
  return hotkeyParts(hk).join(" + ");
}

export function sameHotkey(a: Hotkey, b: Hotkey): boolean {
  return hotkeyDisplay(a) === hotkeyDisplay(b);
}

export function isModifierEvent(e: KeyboardEvent): boolean {
  return ["Control", "Alt", "Shift", "Meta", "OS"].includes(e.key) || /^(Control|Alt|Shift|Meta|OS)(Left|Right)$/.test(e.code);
}

export function modifiersFromEvent(e: KeyboardEvent): string[] {
  const mods: string[] = [];
  if (e.ctrlKey) mods.push("CTRL");
  if (e.altKey) mods.push("ALT");
  if (e.shiftKey) mods.push("SHIFT");
  if (e.metaKey) mods.push("WIN");
  return mods;
}

/** Maps a browser keyboard event to TinyType's canonical key name, or null. */
export function keyFromEvent(e: KeyboardEvent): string | null {
  const code = e.code ?? "";
  let m = /^Key([A-Z])$/.exec(code);
  if (m) return m[1];
  m = /^Digit([0-9])$/.exec(code);
  if (m) return m[1];
  m = /^F([1-9]|1[0-9]|2[0-4])$/.exec(code);
  if (m) return `F${m[1]}`;

  const byCode: Record<string, string> = {
    Space: "SPACE",
    Tab: "TAB",
    Enter: "ENTER",
    NumpadEnter: "ENTER",
    Escape: "ESCAPE",
    Backspace: "BACKSPACE",
    Insert: "INSERT",
    Delete: "DELETE",
    Home: "HOME",
    End: "END",
    PageUp: "PAGEUP",
    PageDown: "PAGEDOWN",
    ArrowUp: "UP",
    ArrowDown: "DOWN",
    ArrowLeft: "LEFT",
    ArrowRight: "RIGHT",
  };
  if (byCode[code]) return byCode[code];

  // Fallback for browsers that do not populate e.code.
  const key = e.key;
  if (/^[a-zA-Z]$/.test(key)) return key.toUpperCase();
  if (/^[0-9]$/.test(key)) return key;
  if (/^F([1-9]|1[0-9]|2[0-4])$/.test(key)) return key;
  const byKey: Record<string, string> = {
    " ": "SPACE",
    Tab: "TAB",
    Enter: "ENTER",
    Escape: "ESCAPE",
    Backspace: "BACKSPACE",
    Insert: "INSERT",
    Delete: "DELETE",
    Home: "HOME",
    End: "END",
    PageUp: "PAGEUP",
    PageDown: "PAGEDOWN",
    ArrowUp: "UP",
    ArrowDown: "DOWN",
    ArrowLeft: "LEFT",
    ArrowRight: "RIGHT",
  };
  return byKey[key] ?? null;
}

export function normalizeHotkey(modifiers: string[], key: string): Hotkey {
  const mods = MODIFIER_ORDER.filter((m) => modifiers.includes(m));
  return { modifiers: [...mods], key };
}

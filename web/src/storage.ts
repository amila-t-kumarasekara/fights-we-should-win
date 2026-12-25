import {useState} from "react";

// Parent pages are keyed by team and opponent. Keep a working copy if
// browser storage is blocked, and show that it could not be saved.
export function useSaved<T>(key: string, initial: T, valid: (v: T) => boolean) {
  const [data, update] = useState<T>(() => {
    try {
      const stored = JSON.parse(localStorage.getItem(key) || "null");
      if (stored && valid(stored)) return stored;
    } catch { /* malformed or unavailable */
    }
    return initial;
  });
  const [failed, fail] = useState(false);

  function save(v: T) {
    update(v);
    try {
      localStorage.setItem(key, JSON.stringify(v));
      fail(false)
    } catch {
      fail(true)
    }
  }

  return [data, save, failed] as const;
}

export const keyFor = (us: string, them: string, kind: string) => `fws.v1.${us}.${them}.${kind}`;
export const warning = "Browser storage unavailable. Changes will be lost on navigation.";

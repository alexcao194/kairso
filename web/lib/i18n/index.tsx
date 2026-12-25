"use client";

import { createContext, Fragment, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { patchUsersMe } from "@/lib/api/endpoints";
import { useAuth } from "@/lib/auth/AuthContext";
import { getDict, loadDict } from "./dict";
import { parseLang, setCurrentLang, type Lang } from "./state";

export type { Lang } from "./state";
export { tr } from "./dict";
export { dateLocale, LANGS, LANG_CODES } from "./state";

const STORAGE_KEY = "kairso-lang";

type LocaleContextValue = {
  lang: Lang;
  setLang: (lang: Lang) => void;
};

const LocaleContext = createContext<LocaleContextValue | undefined>(undefined);

export function LocaleProvider({ children }: { children: ReactNode }) {
  const { user, setUser } = useAuth();
  const [lang, setLangState] = useState<Lang>("vi");
  const adoptedFromServer = useRef(false);
  // Keep non-React formatters in step with the language being rendered.
  setCurrentLang(lang);

  // Switches once the language's messages are there; the last request wins.
  const wanted = useRef<Lang>("vi");
  const show = useCallback((next: Lang) => {
    wanted.current = next;
    loadDict(next).then(
      () => wanted.current === next && setLangState(next),
      () => {
        /* offline: stay in the language on screen */
      },
    );
  }, []);

  // Initial language: the one chosen in this browser, else the browser's own.
  useEffect(() => {
    let stored: string | null = null;
    try {
      stored = localStorage.getItem(STORAGE_KEY);
    } catch {
      /* ignore */
    }
    // English browsers are common in Vietnam, so those keep the default until someone chooses.
    const browser = parseLang(navigator.language);
    const first = parseLang(stored) ?? (browser === "en" ? undefined : browser);
    if (first) show(first);
  }, [show]);

  // Reflect on <html lang> for accessibility.
  useEffect(() => {
    try {
      document.documentElement.lang = lang;
    } catch {
      /* ignore */
    }
  }, [lang]);

  // The server answers in the language of the request (holiday names, messages): ask it again.
  const queries = useQueryClient();
  const fetchedIn = useRef(lang);
  useEffect(() => {
    if (fetchedIn.current === lang) return;
    fetchedIn.current = lang;
    queries.invalidateQueries();
  }, [lang, queries]);

  // When the signed-in user loads, adopt their stored locale (the server is the
  // source of truth across devices). Done once per session.
  useEffect(() => {
    if (!user?.locale || adoptedFromServer.current) return;
    adoptedFromServer.current = true;
    const serverLang = parseLang(user.locale) ?? "vi";
    show(serverLang);
    try {
      localStorage.setItem(STORAGE_KEY, serverLang);
    } catch {
      /* ignore */
    }
  }, [user?.locale, show]);

  const setLang = (next: Lang) => {
    show(next);
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      /* ignore */
    }
    if (user && user.locale !== next) {
      patchUsersMe({ locale: next })
        .then((updated) => setUser(updated))
        .catch(() => {
          /* keep local change even if the sync fails */
        });
    }
  };

  // Remount the subtree on language change so every label (including those
  // read by plain functions via tr()) re-renders in the new language.
  return (
    <LocaleContext.Provider value={{ lang, setLang }}>
      <Fragment key={lang}>{children}</Fragment>
    </LocaleContext.Provider>
  );
}

export function useLocale(): LocaleContextValue {
  const ctx = useContext(LocaleContext);
  if (!ctx) throw new Error("useLocale must be used within a LocaleProvider");
  return ctx;
}

export function useT() {
  return getDict(useLocale().lang);
}

/** The dictionary of a document's own language (a quote's), English until it is loaded. */
export function useDictOf(lang: Lang) {
  const [, rerender] = useState(0);
  useEffect(() => {
    loadDict(lang).then(() => rerender((n) => n + 1), () => {});
  }, [lang]);
  return getDict(lang);
}

"use client";

import "./globals.css";
import { useEffect, useState } from "react";
import { getDict, loadDict } from "@/lib/i18n/dict";
import { parseLang, type Lang } from "@/lib/i18n/state";
import { reportError } from "@/lib/telemetry";

export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  useEffect(() => reportError(error, "react"), [error]);
  const [lang, setLang] = useState<Lang>("vi");
  useEffect(() => {
    try {
      const stored = parseLang(localStorage.getItem("kairso-lang")) ?? "vi";
      loadDict(stored).then(() => setLang(stored), () => setLang("en"));
    } catch {
      /* no storage: Vietnamese */
    }
  }, []);
  const t = getDict(lang).errors;
  return (
    <html lang={lang}>
      <body>
        <div style={{ display: "flex", minHeight: "100dvh", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: 16, padding: 24, textAlign: "center", background: "#F7F7F8" }}>
          <h1 style={{ fontSize: 22, fontWeight: 600, color: "#18181B" }}>{t.crashTitle}</h1>
          <p style={{ maxWidth: 380, fontSize: 14, color: "#52525B" }}>
            {t.crashDesc}
          </p>
          <button
            type="button"
            onClick={() => reset()}
            style={{ marginTop: 8, height: 32, padding: "0 16px", borderRadius: 6, border: "none", background: "#4F46E5", color: "#fff", fontSize: 13, fontWeight: 500, cursor: "pointer" }}
          >
            {t.reload}
          </button>
        </div>
      </body>
    </html>
  );
}

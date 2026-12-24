"use client";

import { useEffect, useState } from "react";

/** The one-time token of an emailed link (…#token=…). Undefined until read, then "" when missing.
 * It is taken out of the address bar so it doesn't stay in the history. */
export function useHashToken(): string | undefined {
  const [token, setToken] = useState<string>();
  useEffect(() => {
    const found = new URLSearchParams(window.location.hash.slice(1)).get("token");
    // Effects run twice in development: the second pass finds the hash already gone.
    setToken((prev) => found ?? prev ?? "");
    if (found) window.history.replaceState(null, "", window.location.pathname);
  }, []);
  return token;
}

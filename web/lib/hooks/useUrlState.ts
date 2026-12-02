"use client";

import { useCallback } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

// router.replace updates the URL asynchronously, so two setters called back to back (e.g. pick a
// project, then clear the module) both read the old window.location and the second undid the first.
// Queue the query string we just asked for and build on it until the browser catches up.
let pending: { path: string; qs: string } | null = null;

function currentParams(pathname: string): URLSearchParams {
  if (pending && pending.path === pathname) return new URLSearchParams(pending.qs);
  return new URLSearchParams(window.location.search);
}

function navigate(router: ReturnType<typeof useRouter>, pathname: string, next: URLSearchParams) {
  const qs = next.toString();
  pending = { path: pathname, qs };
  setTimeout(() => { if (pending?.qs === qs) pending = null; }, 0);
  router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
}

export function useUrlState(key: string, def = ""): [string, (v: string | null) => void] {
  const sp = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const value = sp.get(key) ?? def;

  const set = useCallback(
    (v: string | null) => {
      const next = currentParams(pathname);
      if (v === null || v === "" || v === def) next.delete(key);
      else next.set(key, v);
      navigate(router, pathname, next);
    },
    [key, def, router, pathname],
  );
  return [value, set];
}

/** Update several query params in one navigation (null/"" removes a key). */
export function useSetUrlParams() {
  const router = useRouter();
  const pathname = usePathname();
  return useCallback(
    (patch: Record<string, string | null>) => {
      const next = currentParams(pathname);
      for (const [k, v] of Object.entries(patch)) {
        if (v === null || v === "") next.delete(k);
        else next.set(k, v);
      }
      navigate(router, pathname, next);
    },
    [router, pathname],
  );
}

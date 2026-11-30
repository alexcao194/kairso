"use client";

// Usage analytics (GA4 through Firebase Analytics) and error reporting for the web app.
//
// Analytics only runs when a GA4 measurement ID is configured (FIREBASE_MEASUREMENT_ID at runtime
// for self-hosted installs, NEXT_PUBLIC_FIREBASE_MEASUREMENT_ID at build time for kairso.com), so a
// self-hosted server never reports to anyone unless its admin sets one. No names, emails or task
// content are sent: page views, a few product events and error types only.
//
// Uncaught errors always go to the Kairso server's log (admin console → System), and to GA4 as
// "exception" events when analytics is on.

import { postClientErrors } from "@/lib/api/endpoints";
import { runtimeEnv } from "@/lib/config/env";
import { getFirebaseApp } from "@/lib/firebase/client";

type Params = Record<string, string | number | boolean | undefined>;
type Analytics = import("firebase/analytics").Analytics;

let analytics: Promise<Analytics | null> | null = null;
const RELEASE = process.env.NEXT_PUBLIC_APP_VERSION || "";

export function measurementId(): string {
  return runtimeEnv().firebaseMeasurementId || process.env.NEXT_PUBLIC_FIREBASE_MEASUREMENT_ID || "";
}

function getAnalyticsOnce(): Promise<Analytics | null> {
  if (typeof window === "undefined") return Promise.resolve(null);
  if (!analytics) {
    const id = measurementId();
    analytics = !id
      ? Promise.resolve(null)
      : import("firebase/analytics")
          .then(async ({ getAnalytics, initializeAnalytics, isSupported, setUserProperties }) => {
            if (!(await isSupported())) return null;
            const app = getFirebaseApp(); // built with measurementId (buildFirebaseConfig)
            let a: Analytics;
            try {
              a = initializeAnalytics(app, { config: { anonymize_ip: true } });
            } catch {
              a = getAnalytics(app);
            }
            setUserProperties(a, { app_release: RELEASE || "dev", host_type: location.hostname.endsWith("kairso.com") ? "cloud" : "self_hosted" });
            return a;
          })
          .catch(() => null);
  }
  return analytics;
}

/** Starts analytics if configured. Safe to call more than once. */
export function initTelemetry() {
  void getAnalyticsOnce();
  installErrorHandlers();
}

/** Logs a product event (snake_case name, no personal data in params). */
export function track(name: string, params?: Params) {
  void getAnalyticsOnce().then(async (a) => {
    if (!a) return;
    const { logEvent } = await import("firebase/analytics");
    logEvent(a, name, params);
  });
}

/** Ties events to the signed-in user by their opaque ID (never name or email). */
export function identify(userId: string | null) {
  void getAnalyticsOnce().then(async (a) => {
    if (!a) return;
    const { setUserId } = await import("firebase/analytics");
    setUserId(a, userId);
  });
}

// ---------- errors ----------

const seen = new Set<string>();
let sent = 0;
const MAX_PER_PAGE = 10;

// Noise that says nothing about our code: extensions, cancelled requests, ResizeObserver.
const IGNORE = [/ResizeObserver loop/i, /^Script error\.?$/i, /AbortError/i, /chrome-extension:|moz-extension:/i, /Load failed$/i];

export function reportError(err: unknown, source: "window" | "promise" | "react" = "react") {
  if (typeof window === "undefined") return;
  const e = err instanceof Error ? err : new Error(typeof err === "string" ? err : JSON.stringify(err ?? "unknown"));
  const message = `${e.name}: ${e.message}`.slice(0, 500);
  const stack = (e.stack || "").slice(0, 4000);
  if (IGNORE.some((r) => r.test(message) || r.test(stack))) return;
  const key = message + (stack.split("\n")[1] ?? "");
  if (seen.has(key) || sent >= MAX_PER_PAGE) return;
  seen.add(key);
  sent++;

  track("exception", { description: message.slice(0, 100), fatal: source === "react" });
  postClientErrors({ message, stack, source, url: location.pathname, release: RELEASE }).catch(() => {});
}

let installed = false;
function installErrorHandlers() {
  if (installed || typeof window === "undefined") return;
  installed = true;
  window.addEventListener("error", (ev) => reportError(ev.error ?? ev.message, "window"));
  window.addEventListener("unhandledrejection", (ev) => reportError(ev.reason, "promise"));
}

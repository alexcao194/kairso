"use client";

import { useEffect } from "react";
import { useAuth } from "@/lib/auth/AuthContext";
import { identify, initTelemetry } from "@/lib/telemetry";

/** Starts analytics and error reporting once, and keeps the analytics user ID in step with sign-in. */
export function Telemetry() {
  const { user } = useAuth();
  useEffect(() => initTelemetry(), []);
  useEffect(() => identify(user?.id ?? null), [user?.id]);
  return null;
}

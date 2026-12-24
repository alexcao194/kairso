"use client";

import { useQuery } from "@tanstack/react-query";
import { getAuthMethods } from "../api/endpoints";
import type { MethodsResponse } from "../api/schema";

let cached: Promise<MethodsResponse> | null = null;

/** What this server offers for sign-in. Email + password always works; Google and push need Firebase. */
export function authMethods(): Promise<MethodsResponse> {
  cached ??= getAuthMethods().catch((err) => {
    cached = null;
    throw err;
  });
  return cached;
}

export function useAuthMethods() {
  return useQuery({ queryKey: ["auth-methods"], queryFn: authMethods, staleTime: 5 * 60_000 });
}

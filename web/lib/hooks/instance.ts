"use client";

import { useQuery } from "@tanstack/react-query";
import { getInstance } from "@/lib/api/endpoints";
import { qk } from "@/lib/query/keys";
import { useAuth } from "@/lib/auth/AuthContext";

/** Server name, announcement and whether the signed-in user is an instance admin. */
export function useInstance() {
  const { token } = useAuth();
  return useQuery({ queryKey: qk.instance(), queryFn: () => getInstance(), enabled: !!token, staleTime: 60_000 });
}

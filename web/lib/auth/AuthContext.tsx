"use client";

import { track } from "@/lib/telemetry";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getUsersMe, postAuthFirebaseLogin, postAuthLogin, postAuthPasswordSet, postAuthRegister } from "../api/endpoints";
import type { LoginResponse, UserResponse } from "../api/schema";
import { authMethods } from "./methods";
import { ApiError } from "../api/http";
import { clearTokens, getAccessToken, isTokenExpired, onSessionExpired, refreshAccessToken, setTokens } from "./tokenManager";
import {
  firebaseSignInWithEmail,
  firebaseSignInWithGoogle,
  firebaseSignOut,
} from "../firebase/client";
import { useToast } from "../toast/ToastProvider";
import { tr } from "../i18n/dict";

export function formatAuthError(error: unknown): string {
  if (error instanceof ApiError) {
    const t = tr().auth;
    if (error.status === 401) return t.badCredentials;
    if (error.status === 409) return t.emailInUse;
    if (error.status === 410) return tr().setPassword.badLink;
    if (error.status === 429) return t.tooMany;
    return error.message;
  }
  if (error instanceof TypeError) return tr().auth.network; // fetch could not reach the server
  const e = error as { code?: string; message?: string } | null;
  const code = e?.code || e?.message || "";
  const t = tr().auth;
  if (typeof code !== "string") return t.unknown;
  if (code.includes("auth/invalid-credential") || code.includes("auth/wrong-password"))
    return t.badCredentials;
  if (code.includes("auth/user-not-found")) return t.userNotFound;
  if (code.includes("auth/email-already-in-use")) return t.emailInUse;
  if (code.includes("auth/weak-password")) return t.weakPassword;
  if (code.includes("auth/invalid-email")) return t.invalidEmail;
  if (code.includes("auth/popup-closed-by-user")) return t.popupClosed;
  if (code.includes("auth/too-many-requests")) return t.tooMany;
  if (code.includes("auth/network-request-failed"))
    return t.network;
  return e?.message || t.failed;
}

/** Signed in, or what has to happen first, or why it failed. */
export interface SignInResult {
  ok?: boolean;
  /** Choose a new password with this token to finish signing in. */
  passwordToken?: string;
  /** Finish from the link sent by email. */
  emailSent?: boolean;
  error?: string;
}

interface AuthContextType {
  token: string | null;
  user: UserResponse | null;
  isLoading: boolean;
  error: string | null;
  loginWithEmail: (email: string, pass: string) => Promise<SignInResult>;
  registerWithEmail: (email: string, pass: string, setupCode?: string) => Promise<SignInResult>;
  loginWithGoogle: () => Promise<SignInResult>;
  /** Uses a one-time token to choose a password and signs in. Throws on failure. */
  setPassword: (token: string, newPassword: string) => Promise<void>;
  loginWithAccessToken: (token: string) => Promise<boolean>;
  logout: () => Promise<void>;
  setUser: (u: UserResponse) => void;
  clearError: () => void;
}

const lang = () => document.documentElement.lang || "vi";

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export function AuthProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const toast = useToast();
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<UserResponse | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(
    () =>
      onSessionExpired(() => {
        qc.clear();
        setToken(null);
        setUser(null);
        toast.info(tr().auth.sessionExpired);
      }),
    [qc, toast],
  );

  useEffect(() => {
    let cancelled = false;
    (async () => {
      let stored = getAccessToken();
      if (!stored) return setIsLoading(false);
      try {
        if (isTokenExpired(stored)) stored = (await refreshAccessToken()) ?? stored;
        if (cancelled) return;
        setToken(stored);
        const me = await getUsersMe();
        if (!cancelled) setUser(me);
      } catch (err) {
        // 403 here means the account was disabled by an instance admin: drop the session.
        if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
          clearTokens();
          if (!cancelled) setToken(null);
        }
      } finally {
        if (!cancelled) setIsLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const finishLogin = useCallback(
    async (access: string, refresh?: string, me?: UserResponse) => {
      setTokens(access, refresh);
      qc.clear();
      setToken(access);
      setUser(me ?? (await getUsersMe()));
    },
    [qc],
  );

  const finish = useCallback(
    async (res: LoginResponse): Promise<SignInResult> => {
      if (res.passwordToken) return { passwordToken: res.passwordToken };
      if (res.emailSent) return { emailSent: true };
      if (!res.accessToken) throw new Error(tr().auth.failed);
      await finishLogin(res.accessToken, res.refreshToken);
      return { ok: true };
    },
    [finishLogin],
  );

  const run = useCallback(async <T,>(fn: () => Promise<T>, onFail: (msg: string) => T): Promise<T> => {
    setIsLoading(true);
    setError(null);
    try {
      return await fn();
    } catch (err) {
      const msg = formatAuthError(err);
      setError(msg);
      return onFail(msg);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const value = useMemo<AuthContextType>(
    () => ({
      token,
      user,
      isLoading,
      error,
      loginWithEmail: (email, pass) =>
        run<SignInResult>(async () => {
          let res: LoginResponse;
          try {
            res = await postAuthLogin({ email, password: pass });
          } catch (err) {
            // Accounts from before Kairso passwords: check with Firebase one last time. The server
            // then asks for a new password instead of starting a session.
            if (!(err instanceof ApiError) || err.status !== 401 || !(await authMethods()).firebase) throw err;
            const idToken = await firebaseSignInWithEmail(email, pass);
            res = await postAuthFirebaseLogin({ idToken, passwordSetup: true });
            void firebaseSignOut();
          }
          const out = await finish(res);
          if (out.ok) track("login", { method: "email" });
          return out;
        }, (error) => ({ error })),
      registerWithEmail: (email, pass, setupCode) =>
        run<SignInResult>(async () => {
          const out = await finish(await postAuthRegister({ email, password: pass, setupCode }, { headers: { "Accept-Language": lang() } }));
          track("sign_up", { method: "email" });
          return out;
        }, (error) => ({ error })),
      loginWithGoogle: () =>
        run<SignInResult>(async () => {
          const out = await finish(await postAuthFirebaseLogin({ idToken: await firebaseSignInWithGoogle(), passwordSetup: true }));
          if (out.ok) track("login", { method: "google" });
          return out;
        }, (error) => ({ error })),
      setPassword: async (oneTime, newPassword) => {
        await finish(await postAuthPasswordSet({ token: oneTime, newPassword }));
        track("login", { method: "email" });
      },
      loginWithAccessToken: (raw) =>
        run<boolean>(async () => {
          const t = raw.trim();
          setTokens(t);
          try {
            await finishLogin(t);
          } catch (err) {
            clearTokens();
            throw err;
          }
          return true;
        }, () => false),
      logout: async () => {
        if ((await authMethods().catch(() => null))?.firebase) await firebaseSignOut();
        clearTokens();
        qc.clear();
        setToken(null);
        setUser(null);
      },
      setUser,
      clearError: () => setError(null),
    }),
    [token, user, isLoading, error, run, finish, finishLogin, qc],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within AuthProvider");
  return ctx;
}

import { NextRequest, NextResponse } from "next/server";
import { BACKEND_ORIGIN } from "@/lib/server/oauth";

// Public endpoint the git host calls (GitLab or GitHub: Settings → Webhooks). Forwards the event to
// the API server, which checks the connection secret (GitLab: X-Gitlab-Token; GitHub: the
// X-Hub-Signature-256 body signature). No app signature is added.

const FORWARDED = [
  "content-type",
  "x-gitlab-token",
  "x-gitlab-event",
  "x-gitlab-event-uuid",
  "x-gitlab-instance",
  "x-hub-signature-256",
  "x-github-event",
  "x-github-delivery",
  "x-github-hook-id",
];

const PROVIDERS = new Set(["gitlab", "github"]);

export async function POST(req: NextRequest, { params }: { params: Promise<{ connectionId: string; provider: string }> }) {
  const { connectionId, provider } = await params;
  if (!PROVIDERS.has(provider)) return NextResponse.json({ message: "Not found" }, { status: 404 });
  const headers: Record<string, string> = { Accept: "application/json" };
  for (const name of FORWARDED) {
    const value = req.headers.get(name);
    if (value) headers[name] = value;
  }
  try {
    const upstream = await fetch(`${BACKEND_ORIGIN}/public/git/${encodeURIComponent(connectionId)}/${provider}`, {
      method: "POST",
      headers,
      body: await req.arrayBuffer(),
      cache: "no-store",
    });
    return new NextResponse(await upstream.arrayBuffer(), {
      status: upstream.status,
      headers: { "Content-Type": upstream.headers.get("content-type") || "application/json" },
    });
  } catch (err) {
    const message = err instanceof Error ? err.message : "Could not reach the backend";
    return NextResponse.json({ message }, { status: 502 });
  }
}

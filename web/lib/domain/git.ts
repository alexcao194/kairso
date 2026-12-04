// Git (GitLab/GitHub) helpers: repository URL preview, suggested branch names, status tones.

/** Folds Vietnamese text to lowercase ASCII words joined by "-". */
export function slugify(text: string, max = 40): string {
  const slug = text
    .toLowerCase()
    .replace(/đ/g, "d")
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  if (slug.length <= max) return slug;
  const cut = slug.slice(0, max);
  return cut.includes("-") ? cut.slice(0, cut.lastIndexOf("-")) : cut;
}

/** "#KAIRSO-12" → "KAIRSO-12": what developers write in commits and merge requests. */
export const plainCode = (code: string) => code.replace(/^#/, "");

/** Suggested branch for a task, e.g. "kairso-12-trang-gio-hang". Kairso links it by the code. */
export function branchName(code: string, title: string): string {
  const slug = slugify(title);
  const base = plainCode(code).toLowerCase();
  return slug ? `${base}-${slug}` : base;
}

export type GitProvider = "gitlab" | "github";

export const providerName = (p?: string) => (p === "github" ? "GitHub" : "GitLab");

/** Provider a host implies: github.com is GitHub, gitlab.com is GitLab, others can't be told apart. */
export function providerForHost(baseUrl: string): GitProvider | null {
  try {
    const h = new URL(baseUrl).hostname.toLowerCase();
    if (h === "github.com" || h === "www.github.com") return "github";
    if (h === "gitlab.com") return "gitlab";
  } catch {
    /* not a URL */
  }
  return null;
}

/**
 * Mirrors the server's ParseRepoURL for a live preview: HTTPS, ssh:// and git@host:path clone
 * URLs. provider decides how browser links are trimmed (GitHub repos are always owner/repo).
 * Returns null when the URL can't be read.
 */
export function parseRepoUrl(raw: string, provider?: GitProvider): { baseUrl: string; repoPath: string; provider: GitProvider } | null {
  const s = raw.trim();
  if (!s) return null;
  let host = "";
  let path = "";
  if (s.includes("://")) {
    let u: URL;
    try {
      u = new URL(s);
    } catch {
      return null;
    }
    if (u.protocol === "http:" || u.protocol === "https:") host = `${u.protocol}//${u.host}`;
    else if (u.protocol === "ssh:" || u.protocol === "git+ssh:") host = `https://${u.hostname}`;
    else return null;
    path = decodeURIComponent(u.pathname);
  } else {
    const m = /^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9.-]+):([^/].*)$/.exec(s);
    if (!m) return null;
    host = `https://${m[1]}`;
    path = m[2];
  }
  host = host.toLowerCase().replace("://www.github.com", "://github.com");
  const p = provider ?? providerForHost(host) ?? "gitlab";
  path = path.replace(/^\/+|\/+$/g, "").replace(/\.git$/, "");
  if (p === "github") {
    path = path.split("/").slice(0, 2).join("/").replace(/\.git$/, "");
  } else {
    const inner = path.indexOf("/-/");
    if (inner >= 0) path = path.slice(0, inner);
  }
  const parts = path.split("/");
  if (parts.length < 2 || parts.some((s) => !/^[A-Za-z0-9_.][A-Za-z0-9_.-]*$/.test(s))) return null;
  return { baseUrl: host, repoPath: path, provider: p };
}

/** Public URL the git host calls; the web app forwards it to the API server. */
export const gitWebhookUrl = (origin: string, connectionId: string, provider: string) =>
  `${origin}/api/integrations/git/${connectionId}/${provider === "github" ? "github" : "gitlab"}`;

/** How the host writes a merge request number: !12 on GitLab, #12 on GitHub. */
export const mrRef = (provider: string | undefined, n: string | number) => `${provider === "github" ? "#" : "!"}${n}`;

export const shortSha = (sha?: string) => (sha ? sha.slice(0, 8) : "");

type Tone = "neutral" | "accent" | "success" | "warning" | "danger";

export function pipelineTone(status?: string): Tone {
  switch (status) {
    case "success":
      return "success";
    case "failed":
      return "danger";
    case "running":
    case "pending":
    case "created":
    case "preparing":
    case "waiting_for_resource":
      return "accent";
    case "canceled":
    case "skipped":
    case "manual":
      return "warning";
    default:
      return "neutral";
  }
}

export function mrTone(state?: string): Tone {
  switch (state) {
    case "merged":
      return "success";
    case "closed":
      return "neutral";
    case "opened":
    case "reopened":
      return "accent";
    default:
      return "neutral";
  }
}

/** A connection that has not heard from its git host for this long is flagged on the integrations page. */
export const STALE_DAYS = 3;

export function isStale(lastEventAt?: string): boolean {
  if (!lastEventAt) return false;
  return Date.now() - new Date(lastEventAt).getTime() > STALE_DAYS * 86_400_000;
}

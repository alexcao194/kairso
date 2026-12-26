import Link from "next/link";
import type { ReactNode } from "react";
import { avatarColor, avatarInk, initials } from "@/lib/domain/format";
import { tr } from "@/lib/i18n";

const sizeMap = { xs: 18, sm: 24, md: 32, lg: 36, xl: 56, "2xl": 80 } as const;
const fontMap = { xs: 9, sm: 10, md: 11, lg: 13, xl: 20, "2xl": 28 } as const;
type AvatarSize = keyof typeof sizeMap;

export interface Person {
  id?: string;
  name?: string | null;
  avatar?: string | null;
}

/** Opens a workspace member's profile. Never inside another link or a button. */
export function ProfileLink({ person, className = "", children }: { person: Person; className?: string; children: ReactNode }) {
  if (!person.id) return children;
  return (
    <Link
      href={`/profile/${person.id}`}
      // The card or row around it may be draggable or clickable itself.
      draggable={false}
      onClick={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
      aria-label={tr().profilePage.viewOf(person.name ?? "")}
      className={`pointer-events-auto rounded-full hover:opacity-85 ${className || "inline-flex shrink-0"}`}
    >
      {children}
    </Link>
  );
}

export function Avatar({
  person,
  size = "sm",
  ring = false,
  link = false,
}: {
  person: Person;
  size?: AvatarSize;
  ring?: boolean;
  /** Click to open the member's profile. */
  link?: boolean;
}) {
  if (link) return <ProfileLink person={person}><Avatar person={person} size={size} ring={ring} /></ProfileLink>;
  const px = sizeMap[size];
  const name = person.name ?? "";
  const style = { width: px, height: px, boxShadow: ring ? "0 0 0 2px var(--surface)" : undefined };
  if (person.avatar) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={person.avatar} alt="" title={name} style={style} className="inline-block shrink-0 rounded-full object-cover" />;
  }
  return (
    <span
      className="inline-flex shrink-0 items-center justify-center rounded-full font-semibold"
      style={{ ...style, fontSize: fontMap[size], background: avatarColor(person.id || name), color: avatarInk(person.id || name) }}
      title={name}
    >
      {initials(name)}
    </span>
  );
}

export function AvatarPlaceholder({ size = "sm" }: { size?: AvatarSize }) {
  const px = sizeMap[size];
  return (
    <span
      className="inline-flex shrink-0 rounded-full border border-dashed border-line-strong"
      style={{ width: px, height: px }}
      role="img"
      aria-label={tr().ui.unassigned}
    />
  );
}

export function AvatarGroup({ people, max = 3, size = "sm", link = false }: { people: Person[]; max?: number; size?: AvatarSize; link?: boolean }) {
  if (people.length === 0) return <AvatarPlaceholder size={size} />;
  const shown = people.slice(0, max);
  const rest = people.length - shown.length;
  const px = sizeMap[size];
  return (
    <span className="flex items-center" aria-label={people.map((p) => p.name).join(", ")}>
      {shown.map((p, i) => (
        <span key={p.id ?? i} style={{ marginLeft: i === 0 ? 0 : -7 }}>
          <Avatar person={p} size={size} ring link={link} />
        </span>
      ))}
      {rest > 0 && (
        <span
          className="inline-flex items-center justify-center rounded-full bg-hover text-[11px] font-semibold text-ink-2"
          style={{ width: px, height: px, marginLeft: -6, boxShadow: "0 0 0 2px var(--surface)" }}
        >
          +{rest}
        </span>
      )}
    </span>
  );
}

type Tone = "danger" | "neutral" | "accent";

const toneClass: Record<Tone, string> = {
  danger: "bg-(--badge) text-white",
  neutral: "text-ink-muted",
  accent: "text-accent-ink",
};

export function CountBadge({ value, tone = "neutral" }: { value: number | string; tone?: Tone }) {
  return (
    <span className={`inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full px-1 text-[12px] font-semibold tabular-nums ${toneClass[tone]}`}>
      {value}
    </span>
  );
}

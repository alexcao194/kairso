"use client";

import { Menu } from "@/components/ui/Popover";
import { LANG_CODES, LANGS, useLocale, useT } from "@/lib/i18n";

export function LangToggle() {
  const { lang, setLang } = useLocale();
  const t = useT();
  return (
    <Menu
      align="end"
      trigger={({ ref, open, ...p }) => (
        <button
          ref={ref}
          type="button"
          {...p}
          aria-label={`${t.system.language}: ${LANGS[lang].name}`}
          className={`flex h-8 min-w-8 items-center justify-center rounded-md px-2 text-[12px] font-semibold tracking-wide hover:bg-hover hover:text-ink ${open ? "bg-hover text-ink" : "text-ink-muted"}`}
        >
          {lang.toUpperCase()}
        </button>
      )}
      items={LANG_CODES.map((code) => ({ label: LANGS[code].name, checked: code === lang, onSelect: () => setLang(code) }))}
    />
  );
}

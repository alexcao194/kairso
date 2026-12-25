// Current UI language for non-React code (formatters, domain helpers). Kept in
// sync by LocaleProvider during render, so pure functions read the same
// language the components are rendering in.

/** Every supported language: its own name and the locale dates and numbers are written in. */
export const LANGS = {
  vi: { name: "Tiếng Việt", locale: "vi-VN" },
  en: { name: "English", locale: "en-US" },
  zh: { name: "简体中文", locale: "zh-CN" },
  es: { name: "Español", locale: "es-ES" },
  fr: { name: "Français", locale: "fr-FR" },
  de: { name: "Deutsch", locale: "de-DE" },
  pt: { name: "Português (Brasil)", locale: "pt-BR" },
  ru: { name: "Русский", locale: "ru-RU" },
  ja: { name: "日本語", locale: "ja-JP" },
  ko: { name: "한국어", locale: "ko-KR" },
  id: { name: "Bahasa Indonesia", locale: "id-ID" },
  hi: { name: "हिन्दी", locale: "hi-IN" },
} as const;

export type Lang = keyof typeof LANGS;
export const LANG_CODES = Object.keys(LANGS) as Lang[];

/** The supported language of a stored value or browser tag ("pt-BR" → "pt"), or undefined. */
export function parseLang(value?: string | null): Lang | undefined {
  const code = value?.toLowerCase().split(/[-_]/)[0];
  return LANG_CODES.find((l) => l === code);
}

let current: Lang = "vi";

export const getLang = (): Lang => current;
export const setCurrentLang = (lang: Lang) => {
  current = lang;
};
export const dateLocale = (lang: Lang = current): string => LANGS[lang].locale;

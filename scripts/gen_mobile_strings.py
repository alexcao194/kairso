#!/usr/bin/env python3
"""Generate the mobile apps' UI strings from one source.

Source:  scripts/mobile-strings.json   {"key": ["English", "Tiếng Việt"], ...}
         A count string gives English as {"one": "...", "other": "..."} (Vietnamese has
         one form); it becomes <plurals> on Android and a plural variation on iOS.
         scripts/mobile-strings/<lang>.json   {"key": "translation", ...} for the other languages;
         a count string is {"other": ...} plus the forms the language needs (one, few, many).
Writes:  android/app/src/main/res/values/strings.xml      (English, default)
         android/app/src/main/res/values-<lang>/strings.xml
         ios/Kairso/Resources/Localizable.xcstrings       (every language), InfoPlist.xcstrings

Placeholders are written `%s` (text) and `%d` (integer) in order; they become
`%1$s`/`%2$d` on Android and `%@`/`%lld` on iOS. A translation that
needs another order writes the positions itself: `%2$s … %1$s`.

Run from the repository root:  python3 scripts/gen_mobile_strings.py
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path
from xml.sax.saxutils import escape

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "scripts" / "mobile-strings.json"
ANDROID_RES = ROOT / "android" / "app" / "src" / "main" / "res"
OTHERS = ROOT / "scripts" / "mobile-strings"
# language: (Android folder, iOS language)
LANGS = {"zh": ("values-zh", "zh-Hans"), "es": ("values-es", "es"), "fr": ("values-fr", "fr"),
         "de": ("values-de", "de"), "pt": ("values-pt", "pt"), "ru": ("values-ru", "ru"),
         "ja": ("values-ja", "ja"), "ko": ("values-ko", "ko"), "id": ("values-in", "id"), "hi": ("values-hi", "hi")}
QUANTITIES = ("one", "few", "many", "other")
# Forms Android and iOS expect a translation to have.
FORMS = {"es": {"one", "many", "other"}, "fr": {"one", "many", "other"}, "pt": {"one", "many", "other"},
         "de": {"one", "other"}, "hi": {"one", "other"}, "ru": {"one", "few", "many", "other"}}
# Permission questions, which iOS reads from its own catalog.
INFO_PLIST = {"NSCameraUsageDescription": "permission_camera",
              "NSLocationWhenInUseUsageDescription": "permission_location",
              "NSPhotoLibraryUsageDescription": "permission_photos",
              "NSPhotoLibraryAddUsageDescription": "permission_photos_add"}
IOS_CATALOG = ROOT / "ios" / "Kairso" / "Resources" / "Localizable.xcstrings"


def android_value(text: str) -> str:
    n = 0

    def repl(m: re.Match) -> str:
        nonlocal n
        n += 1
        return f"%{n}${m.group(1)}"

    s = re.sub(r"%([sd])", repl, text) if text.count("%s") + text.count("%d") > 0 else text
    s = escape(s).replace("'", "\\'").replace('"', '\\"').replace("\n", "\\n")
    if s.startswith("@") or s.startswith("?"):
        s = "\\" + s
    return s


def ios_value(text: str) -> str:
    text = re.sub(r"%(\d)\$s", r"%\1$@", re.sub(r"%(\d)\$d", r"%\1$lld", text))
    return text.replace("%s", "%@").replace("%d", "%lld")


def args(text: str) -> list[str]:
    """The placeholders of a text by position, e.g. ["d", "s"]."""
    if placed := re.findall(r"%(\d)\$([sd])", text):
        return [t for _, t in sorted(set(placed))]
    return re.findall(r"%([sd])", text)


def problems(lang: str, source: dict, texts: dict) -> list[str]:
    out = [f"{lang}: {k} is not a string of the app" for k in texts if k not in source]
    for key, (en, _) in source.items():
        value = texts.get(key)
        plural = isinstance(en, dict)
        if not value or isinstance(value, dict) != plural:
            out.append(f"{lang}: {key} is missing or of the wrong kind")
            continue
        forms = value if plural else {"other": value}
        if plural and set(forms) != FORMS.get(lang, {"other"}):
            out.append(f"{lang}: {key} needs the forms {sorted(FORMS.get(lang, {'other'}))}")
        want = args(en["other"] if plural else en)
        out += [f"{lang}: {key} has other placeholders: {t}" for t in forms.values() if args(t) != want]
    return out


def main() -> int:
    data: dict[str, list[str]] = json.loads(SRC.read_text())
    bad = [k for k, v in data.items() if not re.fullmatch(r"[a-z][a-z0-9_]*", k) or len(v) != 2
           or (isinstance(v[0], dict) and set(v[0]) != {"one", "other"})]
    if bad:
        print("invalid entries:", ", ".join(bad), file=sys.stderr)
        return 1

    texts = {"en": {k: v[0] for k, v in data.items()}, "vi": {k: v[1] for k, v in data.items()}}
    wrong = []
    for lang in LANGS:
        texts[lang] = json.loads((OTHERS / f"{lang}.json").read_text())
        wrong += problems(lang, data, texts[lang])
    if wrong:
        print("\n".join(wrong), file=sys.stderr)
        return 1

    folders = {"en": ("values", "en"), "vi": ("values-vi", "vi"), **LANGS}
    for lang, (folder, _) in folders.items():
        d = ANDROID_RES / folder
        d.mkdir(parents=True, exist_ok=True)
        # The catalog is shared with iOS, so some strings are only used there.
        lines = ['<?xml version="1.0" encoding="utf-8"?>',
                 "<!-- Generated by scripts/gen_mobile_strings.py from scripts/mobile-strings.json. DO NOT EDIT. -->",
                 '<resources xmlns:tools="http://schemas.android.com/tools" tools:ignore="UnusedResources">']
        for key, pair in data.items():
            value = texts[lang][key]
            if isinstance(pair[0], dict):
                forms = value if isinstance(value, dict) else {"other": value}
                lines.append(f'    <plurals name="{key}">')
                for q in QUANTITIES:
                    if q in forms:
                        lines.append(f'        <item quantity="{q}">{android_value(forms[q])}</item>')
                lines.append("    </plurals>")
                continue
            fmt = "" if args(value) else ' formatted="false"' if "%" in value else ""
            lines.append(f'    <string name="{key}"{fmt}>{android_value(value)}</string>')
        lines.append("</resources>")
        (d / "strings.xml").write_text("\n".join(lines) + "\n")

    catalog = {"sourceLanguage": "en", "version": "1.0", "strings": {}}

    def unit(text: str) -> dict:
        return {"stringUnit": {"state": "translated", "value": ios_value(text)}}

    def localized(value: str | dict) -> dict:
        return {"variations": {"plural": {q: unit(t) for q, t in value.items()}}} if isinstance(value, dict) else unit(value)

    for key in data:
        catalog["strings"][key] = {"extractionState": "manual", "localizations": {
            ios: localized(texts[lang][key]) for lang, (_, ios) in folders.items()}}
    IOS_CATALOG.parent.mkdir(parents=True, exist_ok=True)
    IOS_CATALOG.write_text(json.dumps(catalog, ensure_ascii=False, indent=2) + "\n")
    plist = {k: catalog["strings"][key] for k, key in INFO_PLIST.items()}
    (IOS_CATALOG.parent / "InfoPlist.xcstrings").write_text(
        json.dumps({**catalog, "strings": plist}, ensure_ascii=False, indent=2) + "\n")
    print(f"Generated {len(data)} strings in {len(folders)} languages")
    return 0


if __name__ == "__main__":
    sys.exit(main())

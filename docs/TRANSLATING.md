# Translating Dream Social

The web interface keeps all of its text in one JSON file per language. You need no programming knowledge to translate it.

## Add a language

1. Copy `apps/web/i18n/messages/en.json` to `apps/web/i18n/messages/<code>.json` (for example `fr.json`). Translate the values, never the keys.
2. Add or edit the entry in `apps/web/i18n/registry.json` and set `"enabled": true`.
3. Run `npm run i18n:check` in `apps/web`.

No code changes are needed. You may translate only part of a file: a missing or empty text is shown in English.

## Registry fields

| Field | Meaning |
|---|---|
| `code` | BCP 47 tag stored in user profiles, for example `pt-BR` or `zh-Hans`. Do not change it once released. |
| `name` | The language written in itself, shown in the picker |
| `dir` | `ltr` or `rtl` |
| `fallback` | Always `en` for now |
| `intl` | Tag used to format dates and numbers |
| `calendar` | Calendar locale id |
| `enabled` | Offered to users |
| `status` | `complete` (every key present, checked by tests), `partial`, or `machine` (not yet checked by a person) |

## Message syntax

This is a small subset of ICU MessageFormat.

| Syntax | Example |
|---|---|
| A value | `Hello {name}` |
| A number, date, or date with time | `{n, number}`, `{d, date}`, `{at, datetime}` |
| Plural (`#` is the number) | `{count, plural, =0 {No files} one {# file} other {# files}}` |
| Choice | `{kind, select, video {Video} other {File}}` |

- Keep every `{name}` exactly as in English. You may move it to wherever your grammar needs it.
- Give every plural the forms your language uses ([CLDR plural rules](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html)): for example `one`, `few`, `many`, `other` in Russian, only `other` in Japanese. `other` is always required.
- Apostrophes are ordinary characters. Do not double them; if your translation tool has an "ICU" mode, turn it off.
- Translate whole sentences. If a sentence cannot be translated as written, open an issue rather than splitting it.

## Testing your translation

Run `npm run dev` and pick your language from the language menu. In development the menu also offers two test languages: `[Pseudo long]` (longer text, to find clipping) and `[Pseudo RTL]` (right-to-left layout).

## What is not covered yet

Some text produced by the server (parts of error messages and platform rules) is still English or Thai.

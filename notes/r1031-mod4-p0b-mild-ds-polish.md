# R-1031 mod-4 P0-B mild design-std polish

## Tip
Local commit on mod4/bot-list-p0b after P1-F e3f859aae (ancestor P0-B e69253aba). **No push.**

## Fixes
1. Selected/current row: .bot-list-card.is-selected / [aria-current="true"] (accent border + surface-3 + inset bar); optional selectedBotId on BotList.
2. Disabled controls: cursor: not-allowed (list + detail CTAs).
3. Replaced non-authoritative --ds-color-* with sec 20.5 / mapped tokens: --ds-text, --ds-text-2, --ds-text-3, --ds-surface, --ds-surface-3, --ds-accent, --ds-warning, --ds-line, --ds-line-strong, --ds-radius-*. Hex fallbacks kept (this tip lacks design-tokens.css).
4. No persistent tip/banner.

## Verify
`ash
cd web && npx vitest run lib/orafo/bot-list-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts
# -> 13 passed
`

## Files
- web/components/bot-mode/bot-list.css
- web/components/bot-mode/bot-list.tsx (minimal selected class)
- 
otes/r1031-mod4-p0b-mild-ds-polish.md

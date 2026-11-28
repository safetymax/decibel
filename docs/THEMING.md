# Theming Decibel

Settings > Appearance edits your own client only (stored on this device). Every UI value is a CSS variable on `:root`; override any of them, or add raw CSS. Export/import themes as `.decibel-theme.json` (`{"decibel_theme":1,"name":"…","vars":{…},"css":"…"}`). Only `--db-*` variables with plain values are taken from the `vars` map; the `css` field is applied as-is.

## Variables

- `--db-font`: "Inter", system-ui, -apple-system, "Segoe UI", sans-serif
- `--db-font-mono`: ui-monospace, "JetBrains Mono", "SFMono-Regular", monospace
- `--db-font-size`: 15px
- `--db-bg`: #111216
- `--db-rail`: #0b0c0f
- `--db-surface`: #17181d
- `--db-surface-2`: #1e2027
- `--db-surface-3`: #262833
- `--db-hover`: rgba(255, 255, 255, 0.05)
- `--db-active`: rgba(255, 255, 255, 0.09)
- `--db-border`: #2a2c36
- `--db-text`: #e7e7ec
- `--db-text-2`: #a6a7b2
- `--db-text-3`: #6f7180
- `--db-accent`: #7c8cff
- `--db-accent-text`: #ffffff
- `--db-accent-soft`: rgba(124, 140, 255, 0.16)
- `--db-ok`: #52d08c
- `--db-warn`: #f2b84b
- `--db-danger`: #f26d6d
- `--db-danger-soft`: rgba(242, 109, 109, 0.14)
- `--db-mention`: rgba(242, 184, 75, 0.12)
- `--db-radius`: 8px
- `--db-radius-lg`: 14px
- `--db-shadow`: 0 12px 40px rgba(0, 0, 0, 0.45)
- `--db-rail-width`: 72px
- `--db-sidebar-width`: 248px
- `--db-members-width`: 248px
- `--db-dur-micro`: 120ms
- `--db-dur-fast`: 160ms
- `--db-dur-base`: 220ms
- `--db-dur-panel`: 280ms
- `--db-ease`: cubic-bezier(0.2, 0, 0, 1)
- `--db-ease-enter`: cubic-bezier(0.05, 0.7, 0.1, 1)
- `--db-ease-exit`: cubic-bezier(0.3, 0, 0.8, 0.15)
- `--db-transition`: var(--db-dur-micro) var(--db-ease)

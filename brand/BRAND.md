# Decibel brand: Dusk

**Vibe:** a modern, non-corporate, safe social space. Think of a small club at golden hour: warm, human, calm, a bit of personality, and nothing shouting. Decided with Max on 2026-11-22.

## Mark
- **Ripple:** a pebble-shaped origin (a voice) with two ripples carrying outward. It reads as a lowercase "d" and as sound. Files: `brand/mark.svg` (color), `brand/mark-mono.svg` (currentColor), `brand/app-icon.svg` (plum tile with the speech-tail corner), plus PNG renders.
- **Colors:** coral origin and outer ripple, butter inner ripple. In mono it is one color.
- **Wordmark:** lowercase **decibel** in Fraunces SemiBold, with the mark on its left, mark height ≈ 1.2× x-height.
- **Avoid:** recoloring outside the palette, adding effects or outlines, rotating, or placing it on busy images.

## Color
| Role | Dark | Light | Use |
|---|---|---|---|
| Backdrop | `#15131c` | `#f2f0f8` | chat area |
| Surfaces | `#1b1824` / `#242030` / `#2e2840` | `#faf9fd` / `#e9e5f2` / `#dcd5ea` | sidebars / inputs, cards / selected |
| Text | `#efeaf6` / `#a59db6` / `#8a829b` | `#1c1729` / `#524a66` / `#655d7a` | primary / secondary / faint |
| Coral (accent) | `#ff8f7e` (ink `#2a0f0b`) | raspberry `#b8325a` (white text) | you, now, primary actions, active server |
| Butter (highlight) | `#f3d67a` | `#7a5800` | unread, mentions ("look here", never alarming) |
| Mint | `#8fd1b0` | `#1d7352` | online, success |
| Sky | `#9db7d5` | `#2f5d96` | links, info |
| Danger | `#ff7a8a` | `#9e2a1f` | destructive actions, errors only |

Light theme is "Dawn": pale lavender with a raspberry accent, deliberately not cream and terracotta. All text pairs are at least 4.5:1 on their intended surfaces. Faint text is never used on surface-3. There is no blurple and no neon.

## Type
- **Fraunces** (OFL), SemiBold: server and channel titles, names, headings, the wordmark.
- **Atkinson Hyperlegible Next** (OFL): all reading and UI text, 15px base, line-height 1.45.
- **JetBrains Mono** (OFL): fingerprints, tokens, code.
- Fonts are self-hosted. No font CDNs.

## Shape
- **The speech tail is the signature, used sparingly:** three soft corners and one tight corner (bottom-left), `--db-tail`. It is used only on **server icons in the rail, the Home tile and the app icon** (and avatars, which are identities like servers: `--db-shape-avatar`).
- **Everything else uses calm, regular shapes:** `--db-radius` 8px for buttons, inputs, menus and cards, `--db-radius-sm` 6px for rows, chips and reactions, `--db-radius-lg` 12px for dialogs and large panels. Not every element should be a blob.
- **Density: waste as little space as possible.** Compact by default: 4px grid, message rows 2-4px vertical padding, 32px row height in lists, no oversized gaps or decorative padding. A comfortable spacing option can come later.
- **Messages span the full width** (no bubbles): grouped by author, name in Fraunces, a subtle hover tint. A mention is a butter-tinted row with a butter edge on the left.
- No pills and no selection pill on the rail. The active server turns coral, and a butter dot means unread. Hairline borders (1px), panels edge to edge.

## Home
The top of the server rail is **Home** (the Ripple mark). Home is about you, not about a server:
- **Friends:** your contacts, online first. Friends always see your **main identity** (by default you join every server as your main identity too). A different identity for some friends means a separate account. Friends and DMs come with M3; until release Home can stay simple.
- **Accounts:** every account on this device with one-click switching, and your identity per server (separate identity or main identity).
- **Make it yours:** quick links to profile, theme, motion and effects settings.

## Voice and motion
- Plain, warm, short sentences. Talk like a person ("Say something to general"). No "boost", no FOMO.
- Calm motion only (see docs/UI-GUIDELINES.md): no flashing, no pulsing, opacity/transform only, and reduce-motion is respected.
- Channels are places: a small marker (coral = you're here, butter = new, gray = quiet) instead of `#`.

Tokens: `brand/tokens.css` (copied into the client and the site).

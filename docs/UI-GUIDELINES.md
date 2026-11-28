# Decibel UI guidelines

From a research pass on 2025-26 guidance (Apple Liquid Glass, Material 3 Expressive, Fluent 2, WCAG 2.2), adapted to
Max's rules: no emoji in UI chrome (SVG icons only), every element has a purpose and explains itself, **no flashing or
fast flicker** (photosensitivity). A dedicated visual design session with Max is still planned; these are the baseline.

## Motion
- Tokens (theme.css): `--db-dur-micro 120ms`, `--db-dur-fast 160ms`, `--db-dur-base 220ms`, `--db-dur-panel 280ms`. Nothing above 400ms.
- Easing: `--db-ease` cubic-bezier(0.2,0,0,1) (standard), `--db-ease-enter` cubic-bezier(0.05,0.7,0.1,1), `--db-ease-exit` cubic-bezier(0.3,0,0.8,0.15). Exits ~0.65x enter duration.
- Animate only `transform` and `opacity`. Never animate layout or large shadows/blur during scroll.
- Don't animate message arrival in the open channel, repeated badges, or voice state that users watch constantly.
- Stagger at most 25ms/item, 8 items, 200ms total.
- Reduced motion: OS `prefers-reduced-motion` **or** the in-app "Reduce motion" toggle (sets `html[data-reduce-motion]`) replaces movement with short opacity fades.
- No flashing at all: nothing faster than 1 Hz, no alternating colors, no pulsing badges. Unread = static dot/bold. Profile effects pass the flash check (max 1 luminance flash per second).

## Accessibility
- Text contrast 4.5:1, UI components 3:1 on every surface state. Never color alone (presence dot has a text label/tooltip).
- Focus ring 2px solid accent, 2px offset, never hidden behind sticky bars (WCAG 2.4.11).
- Targets min 24px; 32px for chat actions, 40px for voice controls.

## Layout and color
- Background never #000; surfaces step up in lightness (bg, surface, surface-2, surface-3).
- Accent slightly desaturated on dark; text primary #E7E7EC, secondary #A6A7B2.
- Chat body 15px / 1.45-1.5; metadata 12px; labels 13-14px.
- Dense, keyboard-first, subtle borders (Linear/Raycast direction); skip heavy glass/glow/gradients in chrome. Expressive visuals belong to user content (profiles, effects, server flair).

## Chat patterns
- Message hover toolbar: appears after ~200ms hover, also on keyboard focus, not while scrolling.
- Reactions: count + pressed state, no burst animations.
- Composer: grows to ~6 lines then scrolls; Enter sends, Shift+Enter newline.
- Loading: skeleton rows for first channel load; spinners only for actions (upload, join).
- Sends: show immediately (pending, reduced opacity), settle on server ack, retry on failure. No success toasts.
- Empty states: one line of purpose + one primary action.

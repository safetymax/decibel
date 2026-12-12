# Decibel design system · Poster

Decision recorded 12 December 2026. Use **Poster**, **Signal D** and **refined Night Rosie** together. This replaces earlier art direction. Dusk and Dawn remain the everyday interface themes. See [interaction and layout rules](../docs/UI-GUIDELINES.md) for screen-by-screen details.

## The promise

Decibel is voice and chat on a server your group runs. One person hosts. Friends join with an invite. The host chooses the software, but a friend deciding whether to show up again is just as important. Make that first impression feel like a gig poster for the group. Make the second visit about people already there.

- Lead with the name, the group and the action. Explain self-hosting in the next breath. Keep the platform and role of each download visible.
- Use “Your server. Your sound.” for the main campaign. Suggested support copy is “One friend runs the server. Everyone else joins with an invite. Talk, chat and share your screen on Decibel.” Pair search titles with “self-hosted voice and chat”. Use the same names for the same destinations across the app, site and host tools.
- Keep English conversational, concrete and short. Prefer “Join with an invite”, “Get the desktop app”, “Run a server”, “Back up your account” and “Return to call”. State what will happen. Avoid guilt, scarcity, streaks, growth language and competitive superlatives.
- Explain the limits of trust at the decision point. A server key matching an invite says nothing about a host’s character. Hosts can read channel posts and can technically hear voice. Direct and group messages are end-to-end encrypted. Keep mailbox metadata, actual retention, logs and other server-specific explanations. A local account needs a backup. Avoid blanket privacy or network claims. Say “No usage analytics” and explain update checks.

## Three levels of expression

1. **Full poster.** Website opening, social preview, launch artwork, press masthead and the initial desktop welcome. One large flat coral field, a single oversized italic name, a waving Rosie, one short line and one main action. Warm paper and plum ink. A deliberate crop can work on a decorative background, but the only readable name must fit. Use it once per view.
2. **Poster strip.** Empty Home, the first live-room feature, a release header, a profile setup or an optional event cover. Compress the same composition into one strip. Use a short display title or a cropped decorative motif, with upright names, counts and actions. Prefer small plum ink illustrations to multiple marks. In persistent surfaces, limit the saturated area to the featured item. A secondary control must remain identifiable on both themes. A returning user should not need to scroll past a billboard to get to a conversation.
3. **Working surface.** Messages, inbox, menus, forms, calls, settings, documentation, moderation and errors. Keep the brand in the ink, typography, shapes, room status, speaking ring and selected action. No ornamental warnings, bright text walls or decorative gradients. Keep the input, reading area and state indicators steady. The landscape was an alternative study. Use it only as optional room art, never the default hero.

## Logo · Signal D

The master is [mark.svg](mark.svg). A 100 × 100 viewBox contains a heavy upright D, center dot and one detached wave. D stroke 15 units with butt ends joined into the outline, round joins. The dot has radius 10 at (40,50). The outer wave is 11 units wide with round ends. Retain the gap between D and wave. Verify the source path, not a tracing. The asymmetric single wave distinguishes the product from generic RSS and casting glyphs.

- On plum, D is #ff816c and dot and wave #ffda87. On coral, use a plum tile behind the color mark or a single ink version. On light surfaces prefer the darker theme pair or a plum tile. In active controls use currentColor when the token pair lacks contrast. No shadows, stretching, rotation, transparency tricks or unrelated recolors.
- In the navigation lockup the symbol is upright, about 1.15–1.3 times the text size. Set the adjacent lowercase “decibel” in upright Fraunces 600–650, tracking around −0.05em. Use 4–8px between mark and name. Give a standalone mark at least the radius of its center dot in clear space. Keep the visible name for first contact.
- Use 16px for favicon tests, 24–32px for controls and 36–44px with the site name. Verify at 1×. A tiny application mark must retain the origin, gap and wave. The app tile has three rounded corners and a tighter bottom-left speech tail. Maintain Dusk, Dawn, Coral, Mono and the existing tray states. No character portraits in system icon slots. In-app Home, native windows, tray, download assets, admin, favicon and press mark should agree.
- The old Ripple symbol, lowercase d and wing badge are historical alternatives. Keep sound arcs as an illustration motif. Do not split recognition across several app logos.

## The poster lockup

Use local Fraunces full italic variable with optical size 144, weight around 850, SOFT 90 and WONK 1 where available. Start at 23% of the composition width, line height 0.98, letter spacing −0.07em and rotation −5°. The unrotated parent reserves overhang for ascenders and descenders. Check the real font file, the dot of the i, both end letters and the final l. Use real text or an accessible drawing with a descriptive alternative. No synthetic italic. Avoid negative tracking on body text.

Reserve about 70% for “decibel” and 30% for Rosie. On the right, turn the illustration roughly 15° in addition to the parent tilt. Aim the waving hand toward the word. Keep the face and both antennae fully visible. Do not let the illustration overlap navigation, buttons or copy. No animation is necessary. A clear upright category line and normal-size name balance the expressive lettering. Never rotate server names, user content, instructions, links or interactive targets.

For a large hero, use a content gutter around 5–6% of the available width. Leave room above the lockup for navigation. Put the headline, supporting line, actions and platform facts below, aligned to the left edge. Keep body copy near 39–46ch, leading about 1.4. At 320–720px fit the entire lockup to its container. Stack actions when needed. Never stretch text to achieve the reference proportions. Adjust for text zoom, localization, late font loading and long names.

## Palette and type

| Role | Dusk | Dawn |
|---|---|---|
| Rail / canvas | #17151f / #1f1c29 | #e4e0ee / #f2f0f8 |
| Panel / input / selection | #26222f / #2f2a3b / #3a3349 | #faf9fd / #e9e5f2 / #dcd5ea |
| Main / supporting / quiet text | #efeaf6 / #b3abc4 / #9a92ab | #1c1729 / #524a66 / #655d7a |
| Primary / on primary | #ff8f7e / #2a0f0b | #b8325a / #ffffff |
| Attention / online | #f3d67a / #8fd1b0 | #7a5800 / #1d7352 |
| Information / danger | #9db7d5 / #ff7a8a | #2f5d96 / #9e2a1f |

Poster paper #ff8069, ink #29162a and warm on-ink #ffe8b2 are a fixed local pair in both themes. Never let cream text sit directly on coral. Use a solid ink primary with cream label, transparent ink outline secondary and a visible ink focus ring with a gap. Use neutral borders for separation. Coral denotes action, butter attention, mint connection, sky information and red a real problem. Always add a word, icon, weight or shape to state. Never rely on color alone. Quiet text is for secondary information on suitable flat backgrounds. Verify actual contrast after blending or applying a custom theme.

Fraunces upright for the name and prominent headings. Atkinson Hyperlegible Next for UI, ordinary names, lists, titles in dense areas and body copy. JetBrains Mono for codes and fingerprints. Keep fonts self-hosted with robust system fallbacks. Start with 15px compact or 16px comfortable chat, 1.45–1.5 leading. Use 13–14px labels, 12px minimum metadata, 16–18px site copy, 1.5–1.6 site leading and 60–70ch documentation measure. Use a 4px spacing scale. Default radii 6px rows, 8px controls, 12px panels, up to 16px for a large feature. Speech tails are for identities, servers, avatars and the app tile.

## Refined Rosie

Use the [seven vector masters](rosie/). The 480 × 372 artboard includes overhang. Preserve proportions, warm hood, deep plum face and contour, swept tuft, lantern eyes, small smile, warm cheeks, connected gold antenna tips, plush collar, coral forewings, deep red hindwings, star detail, and outward-facing butter dots with two arcs. Signature inks include #29162e, #fff0b5, #ffd575, #ff9f45, #ff7264, #eb4354 and #ae284b. The center dots must remain visible beside the face. Keep the contour intact on coral. Preserve each pose’s deliberate asymmetry.

| Vector | When to use |
|---|---|
| night-hey | Primary Poster, greeting, first account, an invitation to get started. Wave toward the name. |
| night-rosie | Neutral identity artwork, press, general decoration and setup. |
| night-voice | Listening, voice onboarding and mic check. Never a replacement for live microphone state. |
| night-rest | Empty room, asleep or retrying server. State the real connection issue separately. |
| night-laugh | Explicitly chosen reaction or celebration. Avoid automatic reactions to messages. |
| night-curious | Empty search, help or a gentle first visit. Never trivialize a safety event. |
| night-tiny | 24–47px contexts. Fewer details and one thick band. Below 24px prefer a functional symbol. |

Use one Rosie per moment. Decorative art is hidden from assistive technology and does not catch clicks. Meaningful artwork has a short alternative. Respect Mascot Off in the app and preserve other characters, existing theme selection, reactions and seasonal opt-ins. The public website uses the campaign Rosie. No automatic blinking, sound, hover chase, flicker, flashing or idle loop. Do not cover safety, report, permission, recovery, warning or identity-change content. Keep SVG assets local, script free and independent of external URLs. Inline copies must avoid document-wide ID collisions. Preserve all old pose identifiers and static paths used by release notes.

## Maintenance and visual checks

Open [the identity sheet](brand.html) locally with the site dependencies installed. Compare the mark at its smallest size, all seven poses and the fixed poster colors. The private study CSS and screenshots in docs/brand are partial visual references. Current layouts live in the app and website.

From the repository root, regenerate affected outputs in this order.

1. Run `node tools/brand.mjs` after changing the master mark, tokens or Rosie. This copies shared styles and builds icon variants and the inline character module.
2. Run `node --experimental-strip-types tools/moth/gen.mjs` to refresh the legacy pose paths in the website, admin UI and news app. Review expressive poses and tiny sizes separately.
3. Run `tools/brand-icons.sh` after mark changes. Check launcher, selectable and tray icons against light and dark backgrounds.
4. Run `node tools/site/social.mjs` to render the 1200 × 630 social card from brand/github/banner.html. Check the wordmark, antenna tips and footer at thumbnail size.
5. Run `tools/site/shots.sh` after client layout changes. Inspect the six images in site/public/shots for clipping, private data and accidental overlays. The script starts temporary local services and uses four fictional profiles.
6. In client run `pnpm check`, `pnpm exec vitest run` and `pnpm build`. In site run `pnpm test`, `pnpm build` and `pnpm test:e2e`. Check the packaged desktop app separately before releasing.

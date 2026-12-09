---
name: "Plattentests — The Listening Crate"
description: "Real weekly record discoveries in a sage-and-charcoal listening room."
colors:
  daylight-bg: "#f3f4ef"
  daylight-ink: "#272d26"
  daylight-muted: "#62695e"
  daylight-line: "#cbd0c5"
  daylight-red: "#bd292e"
  daylight-panel: "#e6e9e0"
  daylight-button-ink: "#fff"
  daylight-deck: "#d3d8cc"
  daylight-deck-edge: "#a4ac99"
  daylight-deck-ink: "#424b38"
  daylight-tab: "#bcc7ae"
  daylight-tab-ink: "#34432c"
  daylight-arm: "#848e78"
  after-hours-bg: "#20231f"
  after-hours-ink: "#eceee5"
  after-hours-muted: "#b0b6a7"
  after-hours-line: "#444b3e"
  after-hours-red: "#f08a82"
  after-hours-panel: "#2d3329"
  after-hours-button-bg: "#ed8278"
  after-hours-button-ink: "#241e19"
  after-hours-deck: "#353d30"
  after-hours-deck-edge: "#151a12"
  after-hours-deck-ink: "#c5cdbb"
  after-hours-tab: "#68785b"
  after-hours-tab-ink: "#fff"
  after-hours-arm: "#b4bba8"
typography:
  display:
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif'
    fontSize: "39px"
    fontWeight: 750
    lineHeight: 1.08
    letterSpacing: "-.035em"
  headline:
    fontSize: "24px"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-.025em"
  title:
    fontSize: "16px"
    fontWeight: 700
    lineHeight: 1.35
  body:
    fontSize: "14px"
    lineHeight: 1.65
  label:
    fontSize: "11px"
    lineHeight: 1.6
rounded:
  control: "4px"
  notice: "5px"
  media: "12px"
  circle: "50%"
spacing:
  xs: "8px"
  sm: "12px"
  md: "16px"
  lg: "24px"
  xl: "32px"
  xxl: "40px"
components:
  button-primary:
    backgroundColor: "{colors.daylight-red}"
    textColor: "{colors.daylight-button-ink}"
    rounded: "{rounded.control}"
    padding: "10px 16px"
  button-primary-dark:
    backgroundColor: "{colors.after-hours-button-bg}"
    textColor: "{colors.after-hours-button-ink}"
    rounded: "{rounded.control}"
    padding: "10px 16px"
  button-secondary:
    backgroundColor: "transparent"
    textColor: "{colors.daylight-ink}"
    rounded: "{rounded.control}"
    padding: "10px 16px"
  button-secondary-hover:
    backgroundColor: "{colors.daylight-panel}"
  search-field:
    backgroundColor: "{colors.daylight-panel}"
    textColor: "{colors.daylight-ink}"
    rounded: "{rounded.control}"
    padding: "12px"
  notice-card:
    backgroundColor: "{colors.daylight-panel}"
    textColor: "{colors.daylight-ink}"
    rounded: "{rounded.notice}"
    padding: "24px"
---

# Design System: Plattentests — The Listening Crate

## Overview

**Creative North Star: "The Listening Crate"**

The user-approved Record Crate + Listening Room combination makes discovery
tactile without turning the app into a dashboard. Real album sleeves sit over
grooved vinyl and a matte turntable; mineral sage by day becomes charcoal olive
after hours. Red retains the Plattentests identity and directs attention.

This records the implemented PWA in `web/`, not the legacy `webui/` or the
standalone concept previews. Ground truth is `web/styles.css`, `web/index.html`,
and `web/js/{app,records,theme}.js`. The five-part direction comment retains the
user-pinned combination and original exploration seed `a35cd6ae`.

**Key Characteristics:**
- Real source artwork leads; physical depth supports the record, not every container.
- One system font, confident headings, restrained metadata, and red actions.
- Phone-first browsing with explicit light/dark controls and honest availability states.

## Colors

### Primary

Daylight red supplies primary actions, links, focus outlines, and active
navigation. After-hours red is softer for text; its separate coral button fill
uses dark ink. The original red brand mark remains independent of the theme.

**The Sticker Ink Rule.** The featured rating sticker stays red with white
numerals in both modes; it must not inherit the after-hours action colors.

### Neutral

Page, panel, ink, muted text, and divider tokens move together between pale
mineral and charcoal palettes. Sage deck, tab, and tonearm tokens describe
physical materials, not additional action colors. Source sleeves keep their
original colors. Sync status pairs its colored dot with explanatory text.
Sidecar tonal ramps are synthesized palette previews, not additional production
tokens.

## Typography

All UI roles inherit the system stack in `typography.display`; no webfont is
required. Heavy, tightly tracked headings contrast with quiet regular-weight
prose, rather than introducing a second display family.

The opening headline uses the display token on phones, (33px) at widths up to
(350px), (37px) from (700px), and (49px) from (960px). Other page headings use
`clamp(32px, 5vw, 49px)`; record-detail titles use `clamp(28px, 4vw, 42px)`.
Section headings use the headline role; record links use the title role.
Body copy generally stays within (65–70ch). Supporting metadata is (11–13px);
search input text is (16px). Headings and record names can wrap.

## Layout

The main and status containers cap at (1160px), including gutters. Gutters are
(22px), reduce to (16px) at widths up to (350px), and become (40px) from (700px).
The shell supports (320px) minimum width and safe-area insets.

- **Phone:** intro → turntable → album → action; two-column record grid.
  Navigation is fixed at the bottom with content clearance.
- **560–699px:** the turntable is centered and capped at (480px).
- **700px+:** intro/album and deck form two columns; the action spans below.
  Records use three columns; detail and Spotify sections split into two columns.
- **960px+:** action joins the left of the deck; navigation moves into the
  header. Collection entries pair (106px) artwork with text, remaining unboxed.

Use the recorded spacing steps for repeated content; wide columns breathe with
(32–60px) gaps. Narrow search forms stack at widths up to (350px).

## Elevation & Depth

**The Material Depth Rule.** Shadows describe the deck edge, lifted sleeve,
rating sticker, detail cover, or open sync panel; ordinary record listings stay
flat and unboxed.

The deck combines a hard lower edge with ambient shadow. Grooves are a literal
radial drawing of vinyl, not a generic decorative gradient. Exact shadows live
in the sidecar. The sleeve hover moves from (−6°) to (−3°) and rises (3px) over
(180ms ease-out); reduced-motion removes the transition. Only the loading
indicator spins, with its animation disabled for reduced motion.

## Shapes

Square covers, a circular platter and score sticker, and a tilted divider tab
carry the record-store vocabulary. The deck rounds gently (7px; 9px on desktop);
buttons and fields use the control radius. The theme picker is pill-shaped
(99px) around circular controls. Spotify and its unavailable state share the
media radius.

The `side-tab` warnings at `web/styles.css:94,206` describe the literal tonearm's
right-border drawing (5px; 7px on desktop), not a card accent. This user-approved
geometry is intentional; no detector ignore or suppression is warranted.

## Components

- **Actions and fields:** Primary and outlined secondary buttons use (13px/650)
  type and at least (48px) height. Primary hover applies `brightness(.92)`;
  secondary hover uses the panel surface. Disabled buttons use (.55) opacity.
  Search fields share the control radius, divider stroke, and (48px) minimum.
  Text links and navigation targets are at least (44px) tall.
- **Focus and navigation:** A (3px) theme-red outline with (5px) offset provides
  visible keyboard focus. Keep the skip link, icon/text navigation labels,
  `aria-current`, labeled theme controls, and `aria-pressed` selection.
- **Theme picker:** (44×44px) sun/moon controls invert ink and background when
  selected. A valid URL `mode` wins, then local preference, then OS appearance.
  Explicit choices update both URL and local storage when available. Theme
  changes update attributes without rerendering content.
- **Featured record:** Use the source's record-of-week flag, propagated from
  its index review link, for the tab label. Without that flag, including older
  snapshots, the highest-rated fallback says “Featured record.” The sleeve and
  turntable open record details, not playback. Covers use real source images
  with an explicit “Cover unavailable” fallback.
- **Collection and detail:** Reuse the same cover, rating, artist/title hierarchy,
  and highlighted-track treatment. Details offer the external source review
  and track list. Saved weekly records are searchable locally; full archive
  search is an explicitly online action.
- **State panels:** Empty, loading, notice, and sync panels use restrained tonal
  surfaces and dividers. Saved-data copy must reflect actual persistence:
  memory-only reviews say they are loaded but not saved. Keep the saved copy
  visible when refresh fails; do not imply that cover art is saved with it.
- **Spotify:** The public configurable playlist ID supplies a direct external
  link and a lazy (352px) iframe. The vendor player stays dark (`theme=0`) in
  both app themes. Its persistent sibling of `#page-content` avoids resets on
  theme changes, sync rerenders, and Highlights ↔ Playlist navigation. Search
  and record-detail routes remove the player; returning or changing connectivity
  can recreate it. Offline/unconfigured states explain why listening is absent.
  Live playlist contents can update separately from saved reviews.

Cover images and Spotify are network content; the service worker caches the
shell, not covers, API responses, or the player. Listening is separate from
playlist mutation: preserve the existing online-only sign-in/authorization,
owner allow-list, worker flow, and explicit production confirmation.

## Do's and Don'ts

### Do:
- **Do** retain real sleeves over vinyl and the original red/white rating sticker in both modes.
- **Do** preserve readable phone headings, visible focus, and comfortable touch targets.
- **Do** distinguish source editorial selection, saved reviews, memory-only data, and online listening.
- **Do** keep the player outside the rerendered page content and retain the direct Spotify link.

### Don't:
- **Don't** turn the turntable into a playback control or present a fallback as the source's record of the week.
- **Don't** replace real content with concept-preview samples or carry simulated storage claims into the PWA.
- **Don't** promise offline artwork, archive search, playback, or playlist creation.
- **Don't** blanket-ban the illustration's native grooves, shadows, or tonearm border, or suppress its detector warnings.

---
name: "Lời Giải Editorial & QueryForge Studio"
description: "Clean, high-contrast Vietnamese question-driven editorial system inspired by Stripe Docs, Wirecutter, and Linear, paired with the QueryForge Studio admin workspace."
---

## Overview

**Lời Giải** is a Vietnamese question-driven editorial guides publication paired with **QueryForge Studio**, its internal AI-assisted, human-reviewed Vietnamese SEO editorial workspace. The aesthetic is calm, authoritative, and documentation-grade—prioritizing scannability, Vietnamese diacritic legibility, and verifiable technical accuracy over decorative flair.

- **Public Editorial ("Lời Giải")**: Warm off-white paper canvas (`#FAFAF9`), crisp white content cards (`#FFFFFF`), 1px hairline dividers (`#E7E5E4`), charcoal ink (`#1C1917`), and restrained deep teal accents (`#0F766E`) with amber highlights (`#D97706`).
- **Admin Workspace ("QueryForge Studio")**: Cool neutral canvas (`#F8FAFC`), white panels (`#FFFFFF`), slate borders (`#E2E8F0`), deep slate ink (`#0F172A`), and tabular numerals for SEO scores, token counts, and USD costs.

## Colors

Color is used functionally for hierarchy, reading comfort, and semantic status. Never use gradients, neon glows, or decorative multi-color badges.

- **Primary (`#0F766E`)**: Deep teal used for primary actions, active navigation indicators, verified source links, and editorial callout accents.
- **Amber (`#D97706`)**: Reserved for review states, caution callouts, and AI-estimated metric indicators.
- **Surfaces**: Warm off-white (`#FAFAF9`) on the public publication; cool slate (`#F8FAFC`) on the internal admin dashboard; pure white (`#FFFFFF`) for cards and reading panels.

```yaml
colors:
  primary: "#0F766E"
  on-primary: "#FFFFFF"
  primary-container: "#F0FDFA"
  on-primary-container: "#0F766E"
  primary-border: "#99F6E4"
  amber: "#D97706"
  on-amber: "#1C1917"
  amber-container: "#FEF3C7"
  on-amber-container: "#92400E"
  success: "#15803D"
  on-success: "#FFFFFF"
  success-container: "#DCFCE7"
  on-success-container: "#166534"
  danger: "#B91C1C"
  on-danger: "#FFFFFF"
  danger-container: "#FEE2E2"
  on-danger-container: "#991B1B"
  light:
    surface: "#FAFAF9"
    surface-card: "#FFFFFF"
    surface-muted: "#F5F5F4"
    border: "#E7E5E4"
    on-surface: "#1C1917"
    on-surface-variant: "#57534E"
    admin-surface: "#F8FAFC"
    admin-border: "#E2E8F0"
    admin-on-surface: "#0F172A"
    admin-on-surface-variant: "#475569"
```

## Typography

Built specifically for crisp Vietnamese diacritics and long-form technical reading:

- **Headlines & UI (`Be Vietnam Pro`)**: Geometric-humanist clarity with generous diacritic clearance.
- **Body (`Be Vietnam Pro`)**: Clean 16px–17px reading scale with 1.65 line-height for effortless scanning.
- **Code & Metrics (`JetBrains Mono`)**: Used for terminal commands, UI path chips, error codes, and tabular numeric figures (`tabular-nums`).

```yaml
typography:
  display-lg:
    fontFamily: "Be Vietnam Pro"
    fontSize: 36px
    fontWeight: 700
    lineHeight: 44px
    letterSpacing: -0.5px
  display-lg-mobile:
    fontFamily: "Be Vietnam Pro"
    fontSize: 26px
    fontWeight: 700
    lineHeight: 34px
    letterSpacing: -0.25px
  headline-lg:
    fontFamily: "Be Vietnam Pro"
    fontSize: 28px
    fontWeight: 700
    lineHeight: 36px
    letterSpacing: -0.3px
  headline-md:
    fontFamily: "Be Vietnam Pro"
    fontSize: 22px
    fontWeight: 600
    lineHeight: 30px
    letterSpacing: -0.2px
  headline-sm:
    fontFamily: "Be Vietnam Pro"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 26px
    letterSpacing: -0.1px
  title-md:
    fontFamily: "Be Vietnam Pro"
    fontSize: 16px
    fontWeight: 600
    lineHeight: 24px
    letterSpacing: 0px
  body-lg:
    fontFamily: "Be Vietnam Pro"
    fontSize: 17px
    fontWeight: 400
    lineHeight: 29px
    letterSpacing: 0px
  body-md:
    fontFamily: "Be Vietnam Pro"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 24px
    letterSpacing: 0px
  body-sm:
    fontFamily: "Be Vietnam Pro"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
    letterSpacing: 0px
  label-lg:
    fontFamily: "Be Vietnam Pro"
    fontSize: 14px
    fontWeight: 600
    lineHeight: 20px
    letterSpacing: 0px
  label-md:
    fontFamily: "Be Vietnam Pro"
    fontSize: 13px
    fontWeight: 500
    lineHeight: 18px
    letterSpacing: 0px
  label-sm:
    fontFamily: "Be Vietnam Pro"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
    letterSpacing: 0.1px
  code-md:
    fontFamily: "JetBrains Mono"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 22px
    letterSpacing: 0px
  code-sm:
    fontFamily: "JetBrains Mono"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 18px
    letterSpacing: 0px
```

## Layout & Spacing

The public blog uses a **Fixed-Max-Width Grid** (`1200px` max-width) with a 12-column desktop split (`8 cols` main feed / `4 cols` sidebar on homepage; 3-column reading layout with `~700px` central article column and sticky TOC on article detail), collapsing cleanly to a single-column `390px` mobile layout. The admin dashboard uses a fixed `240px` left sidebar and a fluid split workspace (`65%` table / `35%` inspector drawer).

```yaml
spacing:
  gutter-xs: 4px
  gutter-sm: 8px
  gutter-md: 16px
  gutter-lg: 24px
  gutter-xl: 32px
  section: 48px
  page-margin: 24px
```

## Elevation & Depth

**Low-contrast outlines** are the primary depth mechanism. Cards, panels, and callout boxes rest on crisp `1px` borders (`#E7E5E4` on public pages, `#E2E8F0` on admin panels) over a subtly tinted canvas rather than heavy drop shadows. Sticky headers and dropdowns use a whisper-light hairline border without backdrop blur.

## Shapes

Restrained, documentation-grade corner radii. Inputs, buttons, and code blocks use `6px`–`8px`; cards and callout panels use `10px`–`12px`; status pills and quick-tag chips use `9999px` (`full`).

```yaml
rounded:
  sm: 6px
  DEFAULT: 8px
  md: 10px
  lg: 12px
  full: 9999px
```

## Motion & Micro-interaction

Interactions are crisp and immediate. Hover transitions on links, cards, and table rows resolve within `120ms`. Accordion disclosures and copy-button confirmations use `180ms ease-out`. No decorative looping animations.

```yaml
motion:
  state-change:
    duration: 120ms
    delay: 0ms
    timingFunction: ease-out
  surface-enter:
    duration: 180ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
```

## Voice & Content Strategy

- **Tone**: Direct, practical, verifiable, zero fluff. Every guide leads with the answer and cites official documentation.
- **Capitalisation**: Sentence case across headings, buttons, and navigation items in natural Vietnamese.
- **Numbers & Dates**: Use `DD/MM/YYYY` for dates (`12/03/2026`), `tabular-nums` for scores (`84/100`), counts (`124`), and USD costs (`$1.42 / $5.00`).

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Badge** → `@components/badge.html` — `badge-numeric`, `badge-dot`
- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Input Field** → `@components/input-field.html` — `input-field-text`, `input-field-icon`
- **Table** → `@components/table.html` — `table-standard`, `table-interactive`, `table-selectable`

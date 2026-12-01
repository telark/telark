---
name: visual-and-layout-changes
description: Use when a request or bug report in the dashboard UI (`ui/`) is about how the UI looks or moves, such as colors, invisible or wrong-colored text, fonts, control sizes, spacing, alignment, compact or responsive behavior, flashes, or content that shifts.
---

# Visual, color and layout changes

Goal: fix what the user sees, checked against what they see rather than against what the code suggests should render. The rules behind this skill are in AGENTS.md → Styling & theme and Layout & responsiveness.

## Start from a screenshot

For a reported visual bug, ask the user for a screenshot before editing, and read it with your image tool. Visual bugs usually depend on which surface an element sits on, which the code alone doesn't show, and guessing costs rounds that change nothing. Measure the screenshot (pixel offsets, bounding boxes) rather than eyeballing it.

Fix only what was reported, with no side adjustments to opacity, spacing or color along the way. If two requests conflict through a single token, say so and ask which wins.

## Colors: surface first

- Identify the surface the element renders on: the page and cards (dark or light, by theme), or a light surface (slide-out panel, modal, dropdown, popover, tooltip). Portals such as dropdowns and popovers render outside the panel that opened them.
- Pick from that surface's palette in `DEFAULT_COLORS` (the table in AGENTS.md). Text that seems missing but can be copied is white on white: a dark-surface token such as `TEXT_PRIMARY` used on a light surface.
- If an antd component spans two surfaces (a `Select`'s control on the page, its dropdown portal on white), don't set its `colorText`; pin the portal side in `src/styles/antd.css` as the existing `.ant-select-dropdown` rules do.
- If only autofilled inputs are white on white, the light surface is missing `color-scheme: light` (see `src/styles/index.css`); no other CSS reaches that color.

## Fonts

Inside `#root`, inline `fontFamily` does nothing, because `#root *` forces Geist with `!important`. Portals (tooltips, menus, popups, toasts) render outside it and take `token.fontFamily` (`FONT_FAMILY`). Monospace goes through the `manifest-code` class.

## Sizes

If a control has the wrong height, look for a `size` prop on it, an inline `height`, a nested `ConfigProvider` around it, and a global rule on its selector in `src/styles/*.css` (one starting from `#root` or `:root`, or a remaining `!important`). The intended values live in `src/constants/layout/controls.ts` and `TOOLBAR_CONTROL`; change those constants, not individual components. A toolbar label that sits off-center usually lacks `boxSizing: 'border-box'` or `lineHeight: TOOLBAR_CONTROL.LINE_HEIGHT`.

## Text a pixel off-center

- Measure the ink, not the layout: headless Playwright in Chromium and Firefox at `deviceScaleFactor` 2 and 1, at several viewport widths, both themes. Crop each element from the screenshot and compare the center of its glyph rows with the center of its painted box, not its layout rect: a box at a fractional position paints on snapped edges, so the rect's center can sit 0.3px off what the eye sees. Cover every variant on the real screens that use it (for pills: default, `OUTLINE`, `MEDIUM` in a table, the truncated `XSMALL` card tags, and the flex pills, whose `META` sites are in the Manage Snapshots and Manage Rollbacks panels, so open them), because a scratch page misses the variants it doesn't build. Report the full range over every sample, and drop one only when its painted height is more than a pixel off its layout height or a second analyzer disagrees by more than 0.3px (a low-contrast fill, such as the neutral pill on the light page), saying how many you dropped, because a box misread on a neighbor's edge hides a wider range.
- Also measure at `deviceScaleFactor` 1.25 and 1.5 (Windows display scaling) and record what you find: a whole-CSS-pixel baseline lands between device pixels there, so pills that center within 0.1px at 1 and 2 keep up to about 0.5px.
- An offset that changes with the width comes from a fractional height (an inherited unitless line height times a smaller font size): the box edges and the baseline round to different pixels depending on where layout puts the box. Chromium rounds the baseline to a whole CSS pixel even at 2x, so caps center only when the height plus the cap height is near an even number. Fix the geometry once (a whole-pixel baseline and the height that centers the caps on it, as the pill rule in `antd.css` does with `text-box-trim`), never with per-site padding nudges. Rounding the old height to the nearest pixel isn't enough: 21px pills kept their caps 0.45px high.
- `text-box-trim` traps: Playwright's Firefox 155 passes the `@supports` test but doesn't trim a box with `overflow: hidden` (use `overflow: clip`, which keeps the ellipsis), and the trim doesn't reach a flex container's text (the flex pills center through a whole-pixel line height instead; a whole-pixel `min-height` alone left them 0.9px high in Chromium). Chromium trims 1/64px short, so the pill rule holds the baseline with `min-height` and `align-content: end`. `center` drops `MEDIUM` and `XSMALL` pills (odd heights) a whole pixel in Chromium when the pill's top sits 0.75px into a pixel: on the scratch page's row offset by 0.75px, at every width from 1024 to 2560 and at DPR 1 and 2, though the real screens measured the same with either value. The price of `end` is that a pill stretched taller than its height keeps its text at the bottom, hence the `align-items` rule in AGENTS.md.
- Keep a `round()` that picks a size off near-ties, where the browsers' different length precision decides the result: the pill rule rounds 1cap inside the sum that picks the baseline. With the raw cap, the default pill sat 0.09px from a rounding tie, and a 1.2 line height landed on it, so Chromium drew a 16px pill where Firefox drew 18px. With the cap rounded, a tie needs a whole-pixel line height, which both browsers compute exactly and round up alike.
- Judge centering on capitals, digits or words with ascenders. A word of x-height letters only ("owner") sits about 0.09em lower in Geist by design.

## Responsive and timing behavior

- First ask whether the viewport is even the right signal. The sidebar (collapsible and resizable) and open panels change the available width at the same viewport size, so measure the container with `useElementWidth`; keep `useMediaQuery` for behavior that depends on the window.
- Anything tied to an animated width reads the measured width, not the toggle flag.
- For "this should give way before that", put `flexShrink: 100000` and `minWidth: 0` on the less important sibling instead of adding a threshold.
- A threshold you can't avoid comes from measuring what the content really needs, not from a constant in another component.
- For an animation that feels slow or janky, measure before retuning it: from the click, sample frame gaps with `requestAnimationFrame` and log `animationstart`, `animationend` and long tasks. Modals were slow from antd's motion steps and janky from the mask blur, not from their duration.
- For sub-second flashes, add temporary `logger.debug` calls with `performance.now()` at the suspected mount points, reproduce, read the log, then remove them. Two loading states in one wait must render identically (`FullPageLoader`, same label or none).

## Layout-shift check

Before finishing, check the change against these:
- Opening a panel doesn't move the page (the `useScrollLock` lock and the content pane's `scrollbar-gutter: stable` are intact).
- Column widths don't change between rows or pages (long text ellipsizes).
- Nothing renders a placeholder that later widens; render nothing until the value is known.
- The first paint uses the real width (`useElementWidth` measures in a layout effect).
- Optional flex children render conditionally, because a zero-width child still takes a `gap`.

## Verify

Run `npm run check-all`, then ask the user for a screenshot of the result in the states that matter: sidebar collapsed and expanded, panel open, narrow and wide.

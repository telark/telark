# Styling and layout rules

The rules every visual change in `ui/` follows; [SKILL.md](../SKILL.md) holds the detail. Paths relative to `ui/`.

## Colors and surfaces

- Colors come only from `DEFAULT_COLORS` (`src/constants/shared/colors.ts`; lint enforces). Status maps to `SUCCESS`, `DANGER`, `WARNING`, `INFO`, `NEUTRAL`; opacity via `withAlpha`, never `rgba()`. Add no keys.
- CSS reads `var(--color-<kebab-key>)` (set by `applyColorVariables()`), with alpha via `color-mix(in srgb, var(--color-…) N%, transparent)`.
- The page follows the theme; overlays are light in both. Pick the surface, then its palette:

  | Surface | Tokens | Traps |
  |---|---|---|
  | Page, cards, settings cards | `PAGE_BG`, `SURFACE_ELEVATED*`, `BORDER_ELEVATED`, `TEXT_PRIMARY`, `TEXT_SECONDARY`, `TEXT_MUTED`, `TEXT_DISABLED`, `CHIP_CUSTOM_BG` | `TEXT_PRIMARY` flips with the theme, so never on an accent fill (`PILL_TEXT`, `TEXT_ON_SURFACE`); dark `BORDER_SUBTLE` is darker than `BORDER_DEFAULT` |
  | Light: panels, modals, dropdowns, popovers, tooltips | `SURFACE_WHITE`, `SURFACE_SUBTLE`, `SURFACE_HOVER`, `SURFACE_BORDER*`, `TEXT_ON_SURFACE*`, `CHIP_ON_SURFACE_*` | Page text tokens render white on white |

  A wrong palette passes every check: if something "shows nothing", suspect white on white.
- Every light surface declares `color-scheme: light` (`.app-panel-surface`, `.auth-root[data-theme='light']`), or Chrome autofills white on white.
- A `settings` save spreads `getCurrentUser()`'s settings at save time (the theme changes from any page). New page colors go in both `PAGE_COLORS` sets and `DEFAULT_COLORS`; only `switchPage` animates a theme switch.
- Status text or icons on the page use the `*_TEXT` tokens; fills, dots and pills keep plain ones.
- A shared control on both surfaces reads a `BUTTON_COLORS` `var()` re-pointed by `.app-panel-surface`, never a `light` prop. Portals use light tokens directly.
- Pills are `<Tag color={getPillColor(accent)}>`, varied only by `TAG_CLASS` modifiers, never call-site styling; pill rows set `align-items`.
- Status → color mappings live only in `STATUS_COLORS`.
- One meaning per color. Teal (`SUCCESS`): logo, primary actions, success; selection and decoration are neutral, except the green "New" tag. Red (`DANGER`): down, failed, refused, incident. Amber (`WARNING`): degraded, drifted, pending, "Beta" tags (a sidebar `MENU_TAGS` tag fades with its label). Scheduled, in progress: `NEUTRAL`.
- Red is never text on the dark page (under 4:1): a red dot or icon beside `TEXT_PRIMARY` (`INCIDENT_DOT_STYLE`, `CloseCircleFilled`).
- Headings skip no level and are styled inline: h1 page title; h2 `SettingsCard` and `PAGE` empty-state titles; h3 `SettingsSubsectionHeader` and `SECTION` empty-state titles.
- Empty states: antd `Empty` with an `EMPTY_CLASS` (`PAGE`, `PANEL`, `SECTION`), icon in `image`, title and text in `description`, buttons as children. A page-ending `PAGE` empty state centers in the content pane, at least 24px below the list toolbar.
- No button box-shadow unless asked.

## Ant Design theme

- Theme antd via `App.tsx`'s `token` and `components`, reusing existing tokens.
- No `ConfigProvider` around a single control (it loses `controlHeight`). Nested providers exist only for the panel surface (`PANEL_THEME`, `OVERLAY_THEME`) and auth pages.
- Base colors go in the root `token`. One focus ring color per surface (`TEXT_SECONDARY` page, `TEXT_ON_SURFACE_MUTED` light). No `colorText` on a component spanning surfaces (`Select`). Every date or time picker (raw `TimePicker` too) passes `DATE_PICKER_POPUP_CLASS` and keeps brand-green selection.
- antd's CSS-in-JS loads first, so our equal selector wins and a deeper antd one beats it. Fix the token first; CSS goes in `antd.css` by surface, starting from `#root` (app, panels) or `:root` (portals) to beat deeper selectors, never `!important`.
- Reuse `src/styles/` classes (`form-item-compact`, `no-asterisk`, `manifest-code`, `tk-scroll-hidden`) before adding one.

## Fonts, sizing and scales

- Control height, radius and font size come from `controls.ts` and `TOOLBAR_CONTROL`: change constants, not components. `size="small"` is the one compact step; no `size="large"`, inline `height` or nested `ConfigProvider` on form controls. Inline `fontFamily` does nothing in `#root`; monospace uses `MONOSPACE_CLASS`.
- Inline values use the scales: `FONT_SIZE`, `FONT_WEIGHT`, `LINE_HEIGHT`, `SPACING`, `RADIUS`, `MOTION`, `Z_INDEX` (the one stacking order; header 100 stays below the panel backdrop 1000). Off-scale values stay literal with a one-line reason. antd tokens stay in `App.tsx`.
- Spread, never rebuild, the composites: `SECTION_LAYOUT.SUBTLE_DIVIDER` and `HAIRLINE.<token>` borders, `STATUS_DOT`, `UNSTYLED_BUTTON` (keeps the focus ring, unlike `all: 'unset'`).
- Settings cards share one spacing scale (`SETTINGS_CONSTANTS.CONTENT`):

-4 title or label to its description (`CARD_TITLE_TO_DESCRIPTION_GAP_PX`, only under text: 0 under a pill row); 4 label to control, control to error or hint, toggle to what it reveals (`FORM_LABEL_GAP`); 12 field to field, heading to content, last field to actions (`FIELD_GAP`); 24 group to group (`GROUP_GAP`); 20 card to card (`GAP_BETWEEN_CARDS`). Build cards from `SettingsField`, `SettingsToggle`, `SettingsStack`, with no inner dividers; inline load failures are `FieldError`s.

## Layout and responsiveness

- Measure, don't guess: compact modes read the container width (`useElementWidth`); viewport queries only for window-dependent behavior.
- Pages scroll in the content pane (`APP_CONFIGS.LAYOUT.CONTENT_ID`), never the window.
- A control that can't apply to the data is not rendered (one version: no compare button); one awaiting a choice the user can still make is disabled with a hint.
- No layout shift: widths never depend on changing content, no placeholder later widens, optional flex children render conditionally.

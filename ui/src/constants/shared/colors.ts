// Hand-mirrored copies that cannot import this file: index.html theme-color and its inline --color-page-bg (both themes), public/telark-*.svg (dark PAGE_BG, SUCCESS, dark TEXT_PRIMARY, TEXT_ON_SURFACE).
export type PageTheme = 'dark' | 'light';

// The page's colors, the only ones that change with the theme. Panels, modals and other
// overlays stay light in both. DEFAULT_COLORS reads these through CSS variables, so a value
// that must be a real color (antd's seeds, a canvas) comes from here, by theme.
const DARK_PAGE_COLORS = {
  PAGE_BG: '#111827',
  HOVER_BG: '#1f2937',
  SURFACE_ELEVATED: '#161f2e',
  SURFACE_ELEVATED_HOVER: '#1c2738',
  TEXT_PRIMARY: '#ffffff',
  TEXT_SECONDARY: '#d1d5db',
  TEXT_MUTED: '#9ca3af',
  TEXT_DISABLED: '#6b7280',
  BORDER_DEFAULT: '#374151',
  BORDER_SUBTLE: '#1f2937',
  BORDER_HOVER: '#4b5563',
  BORDER_ELEVATED: '#2a3648',
  ICON_MUTED: '#4b5563',
  ICON_SECONDARY: '#6b7280',
  CHIP_CUSTOM_BG: '#1f2937',
  SUCCESS_TEXT: '#20C997',
  SUCCESS_TEXT_HOVER: '#1db584',
  SUCCESS_TEXT_ACTIVE: '#1aa572',
  WARNING_TEXT: '#FBC828',
  NEUTRAL_TEXT: '#98a2b3',
} as const;

export const PAGE_COLORS: Record<PageTheme, Record<keyof typeof DARK_PAGE_COLORS, string>> = {
  dark: DARK_PAGE_COLORS,
  light: {
    PAGE_BG: '#f8fafc',
    HOVER_BG: '#f1f5f9',
    SURFACE_ELEVATED: '#ffffff',
    SURFACE_ELEVATED_HOVER: '#f8fafc',
    TEXT_PRIMARY: '#111827',
    TEXT_SECONDARY: '#334155',
    TEXT_MUTED: '#5b6b80', // 4.97:1 on HOVER_BG, the darkest surface it sits on
    TEXT_DISABLED: '#94a3b8',
    BORDER_DEFAULT: '#cbd5e1',
    BORDER_SUBTLE: '#e2e8f0',
    BORDER_HOVER: '#94a3b8',
    BORDER_ELEVATED: '#e2e8f0',
    ICON_MUTED: '#94a3b8',
    ICON_SECONDARY: '#64748b',
    CHIP_CUSTOM_BG: '#f1f5f9',
    // On white the brand green is 2.1:1 and the warning yellow 1.5:1, so their text on the page darkens.
    SUCCESS_TEXT: '#0f766e',
    SUCCESS_TEXT_HOVER: '#115e59',
    SUCCESS_TEXT_ACTIVE: '#134e4a',
    WARNING_TEXT: '#9E4C00',
    NEUTRAL_TEXT: '#5b6b80',
  },
};

// The muted gray as a fill, the same in both themes: its text is dark.
export const MUTED_FILL = '#9ca3af';

export const DEFAULT_COLORS = {
  // Status accents; SUCCESS is also the brand primary.
  SUCCESS: '#20C997',
  DANGER: '#DA3633',
  // One step past DANGER, for critical vulnerabilities only: white text on it is 7.9:1.
  DANGER_STRONG: '#A40E26',
  // Atlassian's bold warning yellow (`background.warning.bold`), user decision, 2026-12-08.
  WARNING: '#FBC828',
  INFO: '#bfdbfe',
  INFO_STRONG: '#2563eb', // info blue that reads on white (5.17:1)
  NEUTRAL: '#98a2b3',
  // The status colors as text and icons on the page, readable in both themes.
  SUCCESS_TEXT: 'var(--color-success-text)',
  WARNING_TEXT: 'var(--color-warning-text)',
  NEUTRAL_TEXT: 'var(--color-neutral-text)',
  // Brand primary interaction states.
  SUCCESS_HOVER: '#1db584',
  SUCCESS_ACTIVE: '#1aa572',
  // Status tints (accent at low alpha).
  SUCCESS_TINT: 'rgba(32, 201, 151, 0.12)',
  DANGER_TINT: 'rgba(218, 54, 51, 0.12)',
  WARNING_TINT: 'rgba(251, 200, 40, 0.12)',
  NEUTRAL_TINT: 'rgba(153, 153, 153, 0.12)',
  // Dark surfaces: the page, then elevated cards one step above it so they read as raised
  // without shadows and still sit below CHIP_CUSTOM_BG used inside them.
  PAGE_BG: 'var(--color-page-bg)',
  HOVER_BG: 'var(--color-hover-bg)',
  SURFACE_ELEVATED: 'var(--color-surface-elevated)',
  SURFACE_ELEVATED_HOVER: 'var(--color-surface-elevated-hover)',
  // Text on dark surfaces.
  TEXT_PRIMARY: 'var(--color-text-primary)',
  TEXT_SECONDARY: 'var(--color-text-secondary)',
  TEXT_MUTED: 'var(--color-text-muted)',
  TEXT_DISABLED: 'var(--color-text-disabled)',
  // Borders on dark surfaces; BORDER_SUBTLE is darker than BORDER_DEFAULT.
  BORDER_DEFAULT: 'var(--color-border-default)',
  BORDER_SUBTLE: 'var(--color-border-subtle)',
  BORDER_HOVER: 'var(--color-border-hover)',
  BORDER_ELEVATED: 'var(--color-border-elevated)',
  // Icons on dark surfaces.
  ICON_MUTED: 'var(--color-icon-muted)',
  ICON_SECONDARY: 'var(--color-icon-secondary)',
  // Chips on dark surfaces; CHIP_ON_SURFACE_* is the light counterpart.
  CHIP_CUSTOM_BG: 'var(--color-chip-custom-bg)',
  // Light surfaces: panels, modals, dropdowns, popovers.
  SURFACE_WHITE: '#ffffff',
  SURFACE_SUBTLE: '#f8fafc',
  SURFACE_HOVER: '#f1f5f9',
  SURFACE_BORDER: '#cbd5e1',
  SURFACE_BORDER_LIGHT: '#e2e8f0',
  TEXT_ON_SURFACE: '#111827',
  TEXT_ON_SURFACE_MUTED: '#64748b',
  TEXT_ON_SURFACE_DISABLED: '#94a3b8',
  CHIP_ON_SURFACE_BG: '#f1f5f9',
  CHIP_ON_SURFACE_TEXT: '#334155',
  // Text and glyphs on a solid accent (pills, primary buttons, badges).
  PILL_TEXT: '#ffffff',
  // Text on the warning pill: Atlassian's `text.warning.inverse`, 9.1:1 on WARNING.
  WARNING_PILL_TEXT: '#292A2E',
  // Overlays, shadows (vary alpha with withAlpha) and text selection.
  OVERLAY_BACKDROP: 'rgba(0, 0, 0, 0.45)',
  SHADOW: 'rgba(0, 0, 0, 0.08)',
  SELECTION_BG: 'rgba(148, 163, 184, 0.35)',
  // Auth pages: their own slate palette with a light and a dark theme.
  AUTH_LIGHT_BG: '#f8fafc',
  AUTH_LIGHT_CARD_BG: '#ffffff',
  AUTH_LIGHT_BORDER: '#e2e8f0',
  AUTH_LIGHT_TEXT: '#0b1f33',
  AUTH_LIGHT_TEXT_MUTED: '#64748b',
  AUTH_LIGHT_DIVIDER: '#f1f5f9',
  AUTH_DARK_TEXT: '#f8fafc',
  AUTH_DARK_TEXT_MUTED: '#94a3b8',
  // YAML syntax highlighting in the manifest viewer (VS Code Dark+).
  IDE_SYNTAX_TEXT: '#d4d4d4',
  IDE_SYNTAX_KEY: '#9cdcfe',
  IDE_SYNTAX_STRING: '#ce9178',
  IDE_SYNTAX_NUMBER: '#b5cea8',
  IDE_SYNTAX_KEYWORD: '#569cd6',
  IDE_SYNTAX_COMMENT: '#6a9955',
  IDE_SYNTAX_COPY_BUTTON: '#c8c8c8',
} as const;

// Fixed by Google's sign-in branding guidelines, so deliberately outside the theme.
export const GOOGLE_BRAND_COLORS = {
  BLUE: '#4285F4',
  GREEN: '#34A853',
  YELLOW: '#FBBC05',
  RED: '#EA4335',
  BUTTON_BG: '#ffffff',
  BUTTON_BORDER: '#dadce0',
  BUTTON_TEXT: '#3c4043',
} as const;

const HEX_SHORT_LENGTH = 4;

const rgbChannels = (color: string): string => {
  if (!color.startsWith('#')) return (color.match(/\d+/g) ?? []).slice(0, 3).join(', ');
  const hex =
    color.length === HEX_SHORT_LENGTH
      ? Array.from(color.slice(1), (c) => c + c).join('')
      : color.slice(1, 7);
  return [0, 2, 4].map((i) => Number.parseInt(hex.slice(i, i + 2), 16)).join(', ');
};

/** A token at another opacity, so alpha variants never become new literals. */
export const withAlpha = (color: string, alpha: number): string =>
  color.startsWith('var(')
    ? `color-mix(in srgb, ${color} ${alpha * 100}%, transparent)`
    : `rgba(${rgbChannels(color)}, ${alpha})`;

const colorVariable = (key: string): string => `--color-${key.toLowerCase().replaceAll('_', '-')}`;

/** CSS can't import this file: every token is exposed as `--color-<kebab-key>` on :root. */
export const applyColorVariables = (
  pageTheme: PageTheme,
  root: HTMLElement = document.documentElement,
): void => {
  Object.entries({ ...DEFAULT_COLORS, ...PAGE_COLORS[pageTheme], MUTED_FILL }).forEach(
    ([key, value]) => root.style.setProperty(colorVariable(key), value),
  );
};

/** A canvas can't read CSS variables: a page token becomes its value for the theme. */
export const resolvePageColor = (color: string, pageTheme: PageTheme): string => {
  const entry = Object.entries(PAGE_COLORS[pageTheme]).find(
    ([key]) => `var(${colorVariable(key)})` === color,
  );
  return entry ? entry[1] : color;
};

interface PillSurface {
  background: string;
  color: string;
}

// A pill is the declared case color itself (user decision, 2026-10-01).
// INFO is too light for a solid fill, so its pill uses the declared INFO_STRONG.
const PILL_NEUTRAL = '#374151';

// White fails AA on these light fills, so their text is dark (user decision, 2026-10-16). The green is
// the exception: every SUCCESS pill has white text, though it is 2.1:1 (user decision, 2026-11-11).
const PILL_DARK_TEXT_FILLS: ReadonlySet<string> = new Set([MUTED_FILL, DEFAULT_COLORS.NEUTRAL]);

const PILL_CASES: Record<string, string> = {
  [DEFAULT_COLORS.SUCCESS]: DEFAULT_COLORS.SUCCESS,
  [DEFAULT_COLORS.DANGER]: DEFAULT_COLORS.DANGER,
  [DEFAULT_COLORS.DANGER_STRONG]: DEFAULT_COLORS.DANGER_STRONG,
  [DEFAULT_COLORS.WARNING]: DEFAULT_COLORS.WARNING,
  [DEFAULT_COLORS.INFO]: DEFAULT_COLORS.INFO_STRONG,
  [DEFAULT_COLORS.NEUTRAL]: DEFAULT_COLORS.NEUTRAL,
  [DEFAULT_COLORS.TEXT_MUTED]: MUTED_FILL,
};

/** Pill background for a case accent (an antd `Tag` color); no accent means the neutral pill. */
export const getPillColor = (accent?: string): string =>
  (accent && PILL_CASES[accent]) || PILL_NEUTRAL;

/** Text color on a pill fill (a `getPillColor` result): dark on the light fills, else white. */
export const getPillTextColor = (fill?: string): string => {
  if (fill === DEFAULT_COLORS.WARNING) return DEFAULT_COLORS.WARNING_PILL_TEXT;
  return fill && PILL_DARK_TEXT_FILLS.has(fill)
    ? DEFAULT_COLORS.TEXT_ON_SURFACE
    : DEFAULT_COLORS.PILL_TEXT;
};

/** Pill background and text color for a case accent; no accent means a neutral pill. */
export const getPillSurface = (accent?: string): PillSurface => {
  const background = getPillColor(accent);
  return { background, color: getPillTextColor(background) };
};

// Only risk accents fill a selected quick filter; every other selection is the neutral fill,
// so a selected filter never reads as a status (never teal).
const QUICK_FILTER_FILL_ACCENTS: ReadonlySet<string> = new Set([
  DEFAULT_COLORS.DANGER,
  DEFAULT_COLORS.WARNING,
]);

/** Quick-filter pill: selected = a filled pill, idle = an outline, so the two never read alike. */
export const getQuickFilterPillColors = (
  accent: string,
  active: boolean,
): PillSurface & { border: string } =>
  active
    ? {
        ...getPillSurface(
          QUICK_FILTER_FILL_ACCENTS.has(accent) ? accent : DEFAULT_COLORS.TEXT_MUTED,
        ),
        border: '1px solid transparent',
      }
    : {
        background: 'transparent',
        color: DEFAULT_COLORS.TEXT_SECONDARY,
        border: `1px solid ${DEFAULT_COLORS.BORDER_HOVER}`,
      };

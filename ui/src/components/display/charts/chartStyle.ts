import {
  CHART_LAYOUT,
  DEFAULT_COLORS,
  PAGE_COLORS,
  SECTION_LAYOUT,
  type PageTheme,
} from '../../../constants';

// Shared G2 styling so every chart sits on its surface with the same quiet chrome.
export const chartTheme = (pageTheme: PageTheme) => ({
  type: pageTheme === 'dark' ? 'classicDark' : 'classic',
  view: { viewFill: 'transparent' },
});

export const chartAxisLabel = (pageTheme: PageTheme) => ({
  title: false,
  line: false,
  tick: false,
  labelFill: PAGE_COLORS[pageTheme].TEXT_MUTED,
  labelFillOpacity: 1,
  labelFontSize: CHART_LAYOUT.AXIS_FONT_SIZE_PX,
});

export const chartLegend = (pageTheme: PageTheme) => ({
  itemMarker: 'circle',
  itemLabelFill: PAGE_COLORS[pageTheme].TEXT_MUTED,
  itemLabelFillOpacity: 1,
  itemLabelFontSize: CHART_LAYOUT.LEGEND_FONT_SIZE_PX,
});

export const CHART_TOOLTIP_CSS = {
  '.g2-tooltip': {
    background: DEFAULT_COLORS.SURFACE_ELEVATED_HOVER,
    border: SECTION_LAYOUT.SUBTLE_DIVIDER,
    color: DEFAULT_COLORS.TEXT_PRIMARY,
    boxShadow: 'none',
  },
  '.g2-tooltip-title': { color: DEFAULT_COLORS.TEXT_PRIMARY },
  '.g2-tooltip-list-item-name-label': { color: DEFAULT_COLORS.TEXT_MUTED },
  '.g2-tooltip-list-item-value': { color: DEFAULT_COLORS.TEXT_PRIMARY },
};

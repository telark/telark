import React, { memo, useMemo } from 'react';
import { Line } from '@ant-design/plots';
import {
  CHART_LAYOUT,
  DEFAULT_COLORS,
  FONT_SIZE,
  FONT_WEIGHT,
  PAGE_COLORS,
  SPACING,
  type PageTheme,
} from '../../../../constants';
import {
  CHART_TOOLTIP_CSS,
  chartAxisLabel,
  chartLegend,
  chartTheme,
} from '../../../../components/display/charts/chartStyle';
import { useSettledSize } from '../../../../components/display/charts/useSettledSize';
import { useResolvedTheme } from '../../../theme';
import { COMPARE_CONFIG as CC, COMPARE_TEXTS as CT } from '../../constants/compare';
import type { ImageComparison } from '../../models/compare';
import {
  chartData,
  chartMarks,
  chartTime,
  chartTooltipTitle,
  lineDashFor,
  type ChartDatum,
  type ChartLabels,
  type ChartMarks,
} from '../../utils/compare';

type ChartMetric = 'memory' | 'cpu';

interface ChartProps {
  title: string;
  data: ChartDatum[];
  marks: ChartMarks;
  labels: ChartLabels;
}

const markLabel = (text: string, fill: string) => ({
  text,
  position: 'right',
  textBaseline: 'bottom',
  fill,
  fontSize: CHART_LAYOUT.AXIS_FONT_SIZE_PX,
});

// The after version's request (dotted) and limit (dashed), and where it first ran.
const annotationsOf = (marks: ChartMarks, theme: PageTheme) => {
  const muted = PAGE_COLORS[theme].TEXT_MUTED;
  return [
    ...(marks.request > 0
      ? [
          {
            type: 'lineY',
            yField: marks.request,
            style: { stroke: muted, lineDash: CC.REQUEST_DASH },
            label: markLabel(CT.CHARTS.REQUEST(marks.request), muted),
          },
        ]
      : []),
    ...(marks.limit > 0
      ? [
          {
            type: 'lineY',
            yField: marks.limit,
            style: { stroke: muted, lineDash: CC.LIMIT_DASH },
            label: markLabel(CT.CHARTS.LIMIT(marks.limit), muted),
          },
        ]
      : []),
    ...(marks.rollout
      ? [
          {
            type: 'lineX',
            xField: marks.rollout,
            style: { stroke: muted },
            label: markLabel(CT.CHARTS.ROLLOUT, muted),
          },
        ]
      : []),
  ];
};

// The before version muted and dashed, the after one solid, so the two stay apart where they meet; one
// version alone is one solid line.
const seriesStyle = ({ a, b }: ChartLabels, theme: PageTheme) => {
  const { TEXT_MUTED, TEXT_PRIMARY } = PAGE_COLORS[theme];
  if (b === undefined) return { domain: [a], range: [TEXT_PRIMARY], lineDash: CC.SOLID };
  return { domain: [a, b], range: [TEXT_MUTED, TEXT_PRIMARY], lineDash: lineDashFor(a) };
};

const CompareChart: React.FC<ChartProps> = memo(({ title, data, marks, labels }) => {
  const { containerRef, size } = useSettledSize();
  const theme = useResolvedTheme();
  const config = useMemo(() => {
    const series = seriesStyle(labels, theme);
    return {
      data,
      autoFit: true,
      theme: chartTheme(theme),
      xField: 't',
      yField: 'value',
      colorField: 'series',
      scale: {
        color: { domain: series.domain, range: series.range },
        y: { nice: true },
      },
      style: { lineWidth: CHART_LAYOUT.LINE_WIDTH_PX, lineDash: series.lineDash },
      axis: {
        x: { ...chartAxisLabel(theme), labelAutoHide: true, labelFormatter: chartTime },
        y: {
          ...chartAxisLabel(theme),
          grid: true,
          gridStroke: PAGE_COLORS[theme].BORDER_ELEVATED,
          gridStrokeOpacity: 1,
          gridLineDash: CHART_LAYOUT.GRID_DASH,
        },
      },
      legend: {
        color: { ...chartLegend(theme), position: 'top', layout: { justifyContent: 'flex-end' } },
      },
      tooltip: { title: chartTooltipTitle },
      interaction: { tooltip: { css: CHART_TOOLTIP_CSS, bounding: { x: 0, y: 0, ...size } } },
      annotations: annotationsOf(marks, theme),
    };
  }, [data, marks, labels, size, theme]);

  return (
    <figure style={{ margin: SPACING.NONE, minWidth: 0 }}>
      <figcaption
        style={{
          fontSize: FONT_SIZE.MD,
          fontWeight: FONT_WEIGHT.SEMIBOLD,
          color: DEFAULT_COLORS.TEXT_PRIMARY,
        }}
      >
        {title}
      </figcaption>
      <div
        ref={containerRef}
        style={{ width: '100%', height: CC.CHART_HEIGHT_PX, overflowX: 'clip' }}
      >
        {size && <Line {...config} />}
      </div>
    </figure>
  );
});

CompareChart.displayName = 'CompareChart';

const METRICS: { metric: ChartMetric; title: string }[] = [
  { metric: 'memory', title: CT.CHARTS.MEMORY },
  { metric: 'cpu', title: CT.CHARTS.CPU },
];

// Memory and CPU per replica over time, both versions on one axis: the charts the mirror's medians come from.
const CompareCharts: React.FC<{ data: ImageComparison; labels: ChartLabels }> = memo(
  ({ data, labels }) => {
    const charts = useMemo(
      () =>
        METRICS.map(({ metric, title }) => ({
          metric,
          title,
          data: chartData(data, metric, labels),
          marks: chartMarks(data, metric, labels.b === undefined),
        })),
      [data, labels],
    );
    return (
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: `repeat(auto-fit, minmax(${CC.CHART_MIN_PX}px, 1fr))`,
          gap: SPACING.XXL,
        }}
      >
        {charts.map((chart) => (
          <CompareChart
            key={chart.metric}
            title={chart.title}
            data={chart.data}
            marks={chart.marks}
            labels={labels}
          />
        ))}
      </div>
    );
  },
);

CompareCharts.displayName = 'CompareCharts';

export default CompareCharts;

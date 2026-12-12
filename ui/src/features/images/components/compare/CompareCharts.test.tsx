import React from 'react';
import { act, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderApp } from '../../../../test';
import { buildCompareSide, buildImageComparison } from '../../../../test/factories/compare';
import { COMPARE_TEXTS as CT } from '../../constants/compare';
import CompareCharts from './CompareCharts';

type Resize = (entries: { contentRect: { width: number; height: number } }[]) => void;
interface Annotation {
  label: { text: string };
}

// G2 draws on a canvas jsdom can't give it: the stub lists the marks the chart was handed.
vi.mock('@ant-design/plots', () => ({
  Line: ({ annotations }: { annotations: Annotation[] }) => (
    <ul>
      {annotations.map((a) => (
        <li key={a.label.text}>{a.label.text}</li>
      ))}
    </ul>
  ),
}));

const resizes: Resize[] = [];

class ResizeObserverStub {
  constructor(resize: Resize) {
    resizes.push(resize);
  }
  observe = vi.fn();
  disconnect = vi.fn();
}

const measure = () =>
  act(() => resizes.forEach((resize) => resize([{ contentRect: { width: 400, height: 200 } }])));

describe('CompareCharts', () => {
  it('marks the after version request, limit and first hour once measured', () => {
    resizes.length = 0;
    vi.stubGlobal('ResizeObserver', ResizeObserverStub);
    renderApp(<CompareCharts data={buildImageComparison()} labels={{ a: 'before', b: 'after' }} />);
    measure();

    expect(screen.getByText(CT.CHARTS.REQUEST(256))).toBeInTheDocument();
    expect(screen.getByText(CT.CHARTS.LIMIT(500))).toBeInTheDocument();
    expect(screen.getAllByText(CT.CHARTS.ROLLOUT)).toHaveLength(2);
    vi.unstubAllGlobals();
  });

  it('marks one version alone with its own request and limit, and no rollout', () => {
    resizes.length = 0;
    vi.stubGlobal('ResizeObserver', ResizeObserverStub);
    const side = buildCompareSide();
    const own = buildCompareSide({
      memory: { ...side.memory, request: 100 * 1_048_576, limit: 200 * 1_048_576 },
    });
    renderApp(
      <CompareCharts
        data={buildImageComparison({ sides: { a: own, b: side } })}
        labels={{ a: 'only' }}
      />,
    );
    measure();

    expect(screen.getByText(CT.CHARTS.REQUEST(100))).toBeInTheDocument();
    expect(screen.getByText(CT.CHARTS.LIMIT(200))).toBeInTheDocument();
    expect(screen.queryByText(CT.CHARTS.ROLLOUT)).not.toBeInTheDocument();
    vi.unstubAllGlobals();
  });

  it('draws no mark a side lacks', () => {
    resizes.length = 0;
    vi.stubGlobal('ResizeObserver', ResizeObserverStub);
    const bare = buildCompareSide({
      cpu: { median: 1, p95: 1, max: 1, request: 0, limit: 0 },
      memory: { median: 1, p95: 1, max: 1, request: 0, limit: 0 },
    });
    const data = buildImageComparison({ workload: null, sides: { a: bare, b: bare } });
    renderApp(<CompareCharts data={data} labels={{ a: 'before', b: 'after' }} />);
    measure();

    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    expect(screen.getAllByRole('list')).toHaveLength(2);
    vi.unstubAllGlobals();
  });
});

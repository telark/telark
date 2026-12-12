import React from 'react';
import { act, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CHART_LAYOUT } from '../../../constants';
import { chartAxisLabel, chartLegend, chartTheme } from './chartStyle';
import { useSettledSize } from './useSettledSize';

type Resize = (entries: { contentRect: { width: number; height: number } }[]) => void;

// jsdom has no ResizeObserver: this one hands the test the callback the hook registers.
const observed: { resize?: Resize; disconnect: ReturnType<typeof vi.fn> } = { disconnect: vi.fn() };

class ResizeObserverStub {
  constructor(resize: Resize) {
    observed.resize = resize;
  }
  observe = vi.fn();
  disconnect = observed.disconnect;
}

const Probe: React.FC = () => {
  const { containerRef, size } = useSettledSize();
  return <div ref={containerRef}>{size ? `${size.width}x${size.height}` : 'unmeasured'}</div>;
};

const resize = (width: number, height: number) =>
  act(() => observed.resize?.([{ contentRect: { width, height } }]));

describe('useSettledSize', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('takes the first size at once and a later one once the resize settles', () => {
    vi.useFakeTimers();
    vi.stubGlobal('ResizeObserver', ResizeObserverStub);
    const { unmount } = render(<Probe />);
    expect(screen.getByText('unmeasured')).toBeInTheDocument();

    resize(400, 200);
    expect(screen.getByText('400x200')).toBeInTheDocument();

    resize(300, 200);
    resize(320, 200);
    expect(screen.getByText('400x200')).toBeInTheDocument();
    act(() => vi.advanceTimersByTime(CHART_LAYOUT.RESIZE_SETTLE_MS));
    expect(screen.getByText('320x200')).toBeInTheDocument();

    resize(320, 200);
    act(() => vi.advanceTimersByTime(CHART_LAYOUT.RESIZE_SETTLE_MS));
    expect(screen.getByText('320x200')).toBeInTheDocument();

    unmount();
    expect(observed.disconnect).toHaveBeenCalled();
  });
});

const Detached: React.FC = () => {
  const { size } = useSettledSize();
  return <span>{size ? 'measured' : 'no container'}</span>;
};

it('waits for a container to watch', () => {
  vi.stubGlobal('ResizeObserver', ResizeObserverStub);
  observed.resize = undefined;
  render(<Detached />);

  expect(observed.resize).toBeUndefined();
  expect(screen.getByText('no container')).toBeInTheDocument();
  vi.unstubAllGlobals();
});

describe('chart style', () => {
  it.each([
    ['dark', 'classicDark'],
    ['light', 'classic'],
  ] as const)('themes a %s page', (page, type) => {
    expect(chartTheme(page).type).toBe(type);
    expect(chartAxisLabel(page).labelFontSize).toBe(CHART_LAYOUT.AXIS_FONT_SIZE_PX);
    expect(chartLegend(page).itemLabelFontSize).toBe(CHART_LAYOUT.LEGEND_FONT_SIZE_PX);
  });
});

import { useEffect, useRef, useState } from 'react';
import { CHART_LAYOUT } from '../../../constants';

export type ChartSize = { width: number; height: number };

// G2's autoFit only re-measures on the window's `resize` event, so watch the container: a new
// size re-renders the chart, which re-measures. A full render is costly, so it waits for the end.
export const useSettledSize = () => {
  const containerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState<ChartSize | null>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;
    let timer = 0;
    let measured = false;
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      const settle = () =>
        setSize((prev) =>
          prev?.width === width && prev.height === height ? prev : { width, height },
        );
      window.clearTimeout(timer);
      if (measured) timer = window.setTimeout(settle, CHART_LAYOUT.RESIZE_SETTLE_MS);
      else settle();
      measured = true;
    });
    observer.observe(container);
    return () => {
      window.clearTimeout(timer);
      observer.disconnect();
    };
  }, []);

  return { containerRef, size };
};

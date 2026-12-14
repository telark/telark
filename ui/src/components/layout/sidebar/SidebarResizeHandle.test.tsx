import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { SIDEBAR_LAYOUT } from '../../../constants';
import SidebarResizeHandle from './SidebarResizeHandle';

const HANDLE = SIDEBAR_LAYOUT.RESIZE_HANDLE;

describe('sidebar resize handle', () => {
  it('is a vertical separator with its own name', () => {
    render(<SidebarResizeHandle onResize={vi.fn()} />);

    const separator = screen.getByRole('separator', { name: HANDLE.ARIA_LABEL });

    expect(separator).toHaveAttribute('aria-orientation', 'vertical');
  });

  it('resizes with the pointer only while it is dragged', () => {
    const onResize = vi.fn();
    render(<SidebarResizeHandle onResize={onResize} />);

    fireEvent.mouseMove(document, { clientX: 100 });
    expect(onResize).not.toHaveBeenCalled();

    fireEvent.mouseDown(screen.getByRole('separator'));
    fireEvent.mouseMove(document, { clientX: 240 });
    expect(onResize).toHaveBeenLastCalledWith(240);
    expect(document.body).toHaveAttribute(HANDLE.DRAGGING_ATTR);

    fireEvent.mouseUp(document);
    fireEvent.mouseMove(document, { clientX: 300 });
    expect(onResize).toHaveBeenCalledTimes(1);
    expect(document.body).not.toHaveAttribute(HANDLE.DRAGGING_ATTR);
  });
});

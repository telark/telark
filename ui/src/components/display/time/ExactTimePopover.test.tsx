import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import ExactTimePopover from './ExactTimePopover';

describe('exact time popover', () => {
  it('reaches the absolute time by keyboard focus', async () => {
    const exact = 'Jan 15, 2026, 12:00 PM';
    render(<ExactTimePopover exact={exact} text="2 hours ago" />);

    const trigger = screen.getByRole('button', { name: exact });
    expect(trigger).toHaveTextContent('2 hours ago');

    trigger.focus();

    expect(await screen.findByRole('tooltip')).toHaveTextContent(exact);
  });
});

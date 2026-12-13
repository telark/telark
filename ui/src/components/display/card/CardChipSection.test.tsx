import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { CARD_LAYOUT, CARD_MORE_LABEL } from '../../../constants';
import { renderApp } from '../../../test';
import CardChipSection from './CardChipSection';

const LABELS = ['require-labels', 'deny-privileged', 'pin-images', 'limit-memory', 'read-only-fs'];
const ITEMS = LABELS.map((label) => ({ key: label, label, icon: <span /> }));

describe('CardChipSection', () => {
  it('caps the chips and lets the keyboard reach the rest through the "+N" chip', async () => {
    const { user } = renderApp(<CardChipSection label="Policies" items={ITEMS} emptyText="None" />);
    const hidden = LABELS.slice(CARD_LAYOUT.MAX_POLICY_CHIPS);

    expect(screen.getAllByRole('listitem')).toHaveLength(CARD_LAYOUT.MAX_POLICY_CHIPS + 1);
    expect(screen.getByText(LABELS[0])).toHaveAttribute('title', LABELS[0]);
    const more = screen.getByRole('button', { name: hidden.join(', ') });
    expect(more).toHaveTextContent(CARD_MORE_LABEL(hidden.length));

    await user.tab();

    expect(more).toHaveFocus();
  });
});

import { render, screen } from '@testing-library/react';
import { ConfigProvider, Select, theme } from 'antd';
import { describe, expect, it } from 'vitest';
import { DEFAULT_COLORS } from '../shared/colors';
import { SELECT_THEME } from './panels';

const GROUP = 'Balanced';

describe('SELECT_THEME', () => {
  // The dropdown is white in both themes, so a group title takes the light surface's muted ink.
  it.each([
    ['dark', theme.darkAlgorithm],
    ['light', theme.defaultAlgorithm],
  ])('gives option group titles readable ink in the %s theme', (_, algorithm) => {
    render(
      <ConfigProvider theme={{ algorithm, components: { Select: SELECT_THEME } }}>
        <Select open options={[{ label: GROUP, options: [{ value: 'qwen3', label: 'qwen3' }] }]} />
      </ConfigProvider>,
    );

    expect(screen.getByText(GROUP)).toHaveStyle({ color: DEFAULT_COLORS.TEXT_ON_SURFACE_MUTED });
  });
});

import { act } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { renderAppHook } from '../../../../test';
import type { PolicyEntry } from '../components/create';
import { usePlanPolicies } from './usePlanPolicies';

const IMAGES: PolicyEntry = {
  templateID: 'allowed-images',
  params: { registries: ['registry.example.com'] },
};
const DELETES: PolicyEntry = { templateID: 'block-delete', params: {} };

describe('usePlanPolicies', () => {
  it('sets one param of one policy and leaves the rest as they were', () => {
    const { result } = renderAppHook(() => usePlanPolicies([IMAGES, DELETES]));

    act(() => result.current.handlePolicyParamChange(0, 'tags', ['stable']));

    expect(result.current.policies).toEqual([
      { ...IMAGES, params: { registries: ['registry.example.com'], tags: ['stable'] } },
      DELETES,
    ]);
    expect(result.current.policies[1]).toBe(DELETES);
  });
});

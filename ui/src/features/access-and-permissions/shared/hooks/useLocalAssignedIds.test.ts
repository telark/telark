import { act } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { renderAppHook } from '../../../../test';
import { useLocalAssignedIds } from './useLocalAssignedIds';

describe('useLocalAssignedIds', () => {
  it('keeps a local removal, then resets to the refs of the next entity', () => {
    const first = { refs: undefined as string[] | undefined };
    const second = { refs: ['b', 'c'] };
    const { result, rerender } = renderAppHook(
      ({ entity }) => useLocalAssignedIds(entity, entity.refs),
      { initialProps: { entity: first } },
    );
    expect(result.current[0]).toEqual([]);

    act(() => result.current[1](['a']));
    rerender({ entity: first });
    expect(result.current[0]).toEqual(['a']);

    rerender({ entity: second });
    expect(result.current[0]).toEqual(['b', 'c']);

    rerender({ entity: { refs: undefined } });
    expect(result.current[0]).toEqual([]);
  });
});

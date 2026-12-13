import { describe, expect, it } from 'vitest';
import { overflowingColumnKeys } from './utils';

const COLUMNS = [
  { key: 'name', width: 200 },
  { key: 'type', width: 100 },
  { key: 'created', width: 150 },
  { key: 'actions', width: 80 },
];
const DROPPABLE = ['created', 'missing', 'type'];

describe('overflowingColumnKeys', () => {
  it.each([
    ['nothing while every width fits', 530, 0, []],
    ['the least important column first', 500, 0, ['created']],
    ['the next one too, skipping a key no column has', 300, 0, ['created', 'type']],
    ['no more than the droppable ones', 100, 0, ['created', 'type']],
    ['for the selection column too', 530, 23, ['created']],
    ['nothing before the box is measured', 0, 0, []],
  ])('drops %s', (_, available, reserved, expected) => {
    expect(overflowingColumnKeys(COLUMNS, DROPPABLE, available, reserved)).toEqual(expected);
  });

  it('counts a column without a numeric width as zero', () => {
    const columns = [...COLUMNS, { key: 'flexible', width: '20%' }];

    expect(overflowingColumnKeys(columns, DROPPABLE, 530, 0)).toEqual([]);
  });
});

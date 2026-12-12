import { screen } from '@testing-library/react';

/** The dashboard box titled `title`. Boxes are sections without their own accessible name. */
export const findBox = async (title: string): Promise<HTMLElement> => {
  const heading = await screen.findByRole('heading', { name: title });
  const box = heading.closest<HTMLElement>('section');
  if (!box) throw new Error(`No box titled ${title}`);
  return box;
};

/** Each grid row's box titles, in order. A row is the boxes' common parent. */
export const boxTitlesByRow = (): string[][] => {
  const rows = new Map<Element | null, string[]>();
  for (const box of document.querySelectorAll('section')) {
    const title = box.querySelector('header h2')?.textContent ?? '';
    rows.set(box.parentElement, [...(rows.get(box.parentElement) ?? []), title]);
  }
  return [...rows.values()];
};

import { vi } from 'vitest';

/** Records the file name of every download the app hands to the browser, without navigating. */
export const captureDownloads = (): string[] => {
  const names: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function click(
    this: HTMLAnchorElement,
  ) {
    names.push(this.download);
  });
  return names;
};

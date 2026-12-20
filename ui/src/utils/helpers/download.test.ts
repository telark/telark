import { describe, expect, it } from 'vitest';
import { captureDownloads } from '../../test/helpers/downloads';
import { filenameFromContentDisposition, saveBlobAs } from './download';

describe('filenameFromContentDisposition', () => {
  it.each([
    ['a quoted name', 'attachment; filename="report-G2.json"', 'report-G2.json'],
    ['a bare name', 'attachment; filename=report.yaml', 'report.yaml'],
    ['a name followed by parameters', 'attachment; filename="a.json"; size=4', 'a.json'],
    ['no name', 'attachment', 'fallback.txt'],
    ['an empty name', 'attachment; filename=""', 'fallback.txt'],
    ['no header', undefined, 'fallback.txt'],
  ])('reads %s', (_label, header, expected) => {
    expect(filenameFromContentDisposition(header, 'fallback.txt')).toBe(expected);
  });
});

describe('saveBlobAs', () => {
  it('hands the blob to the browser under the given name', () => {
    const downloads = captureDownloads();

    saveBlobAs(new Blob(['{}']), 'snapshot.json');

    expect(downloads).toEqual(['snapshot.json']);
  });
});

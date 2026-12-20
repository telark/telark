import { OBJECT_URL_REVOKE_DELAY_MS } from '../../constants';

const FILENAME_PARAM = 'filename=';

/** Hands a blob to the browser as a file download under `filename`. */
export const saveBlobAs = (blob: Blob, filename: string): void => {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), OBJECT_URL_REVOKE_DELAY_MS);
};

/** The file name a Content-Disposition header names, or `fallback` when it names none. */
export const filenameFromContentDisposition = (header: unknown, fallback: string): string => {
  if (typeof header !== 'string') return fallback;
  const start = header.indexOf(FILENAME_PARAM);
  if (start === -1) return fallback;
  const rest = header.slice(start + FILENAME_PARAM.length);
  const end = rest.indexOf(';');
  const name = (end === -1 ? rest : rest.slice(0, end)).trim().replaceAll('"', '');
  return name === '' ? fallback : name;
};

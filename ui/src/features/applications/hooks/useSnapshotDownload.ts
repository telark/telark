import { useCallback, useState } from 'react';
import { App as AntdApp } from 'antd';
import type { ExtendedAxiosError } from '../../../api/client/normalize';
import logger from '../../../logging';
import { downloadSnapshotManifest } from '../clients';
import { APPLICATIONS_ERROR_MESSAGES, APPLICATIONS_UI } from '../constants';
import type { ApplicationSnapshotSummary, SnapshotDownloadFormat } from '../models';

const ui = APPLICATIONS_UI.SECTIONS.SNAPSHOTS;

// Downloads one snapshot in the chosen format, and tells the user when it fails.
export function useSnapshotDownload(snapshot: ApplicationSnapshotSummary) {
  const { message } = AntdApp.useApp();
  const [downloading, setDownloading] = useState(false);

  const download = useCallback(
    (format: SnapshotDownloadFormat): void => {
      setDownloading(true);
      downloadSnapshotManifest(
        snapshot.id,
        { namespace: snapshot.namespace, generation: snapshot.generation },
        format,
      )
        .then(() => setDownloading(false))
        .catch((err: unknown) => {
          setDownloading(false);
          logger.warn(APPLICATIONS_ERROR_MESSAGES.CLIENT.DOWNLOAD_SNAPSHOT_FAILED, err);
          const missing = (err as ExtendedAxiosError).normalized?.isNotFound === true;
          message.error(missing ? ui.DOWNLOAD_MISSING : ui.DOWNLOAD_ERROR);
        });
    },
    [message, snapshot.id, snapshot.namespace, snapshot.generation],
  );

  return { downloading, download };
}

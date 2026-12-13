import { useCallback, useState } from 'react';
import { App as AntdApp } from 'antd';
import logger from '../../../logging';
import { fetchUserById, updateUser } from '../../access-and-permissions/users/clients';
import { getCurrentUser, setCurrentUser } from '../../auth/utils/session/user';
import { IMAGES_CONFIG, IMAGES_TEXTS } from '../constants/images';
import type { ImagesView } from '../models/images';

// Saves run one at a time, and a choice overtaken while it waits sends nothing, so the server
// keeps the last one.
let saveQueue: Promise<void> = Promise.resolve();
let latestChoice = 0;

const storedView = (): ImagesView =>
  getCurrentUser()?.settings?.imagesView ?? IMAGES_CONFIG.DEFAULT_VIEW;

// The server replaces settings whole, so the save starts from a fresh record.
const saveView = async (userId: string, view: ImagesView): Promise<void> => {
  const fresh = (await fetchUserById(userId, true)).data;
  const saved = await updateUser(userId, { settings: { ...fresh.settings, imagesView: view } });
  setCurrentUser(saved.data);
};

/** The Images list's view, kept on the user record (settings.imagesView). */
export function useImagesView(): [ImagesView, (view: ImagesView) => void] {
  const { message } = AntdApp.useApp();
  const [view, setView] = useState<ImagesView>(storedView);

  const choose = useCallback(
    (next: ImagesView) => {
      setView(next);
      const userId = getCurrentUser()?.id;
      if (!userId) return;
      latestChoice += 1;
      const choice = latestChoice;
      const isLatest = () => choice === latestChoice;
      saveQueue = saveQueue
        .then(() => (isLatest() ? saveView(userId, next) : undefined))
        .catch((error: unknown) => {
          logger.error(IMAGES_TEXTS.SAVE_VIEW_FAILED, error);
          if (!isLatest()) return;
          setView(storedView());
          message.error(IMAGES_TEXTS.SAVE_VIEW_FAILED);
        });
    },
    [message],
  );

  return [view, choose];
}

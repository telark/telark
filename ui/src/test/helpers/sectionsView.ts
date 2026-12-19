import { screen, within } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';
import { COMPARE_TEXTS } from '../../features/images/constants/compare';
import type { SectionsView } from '../../features/images/models/compare';

export const pickSectionsView = (user: UserEvent, view: SectionsView): Promise<void> =>
  user.click(
    within(screen.getByRole('radiogroup', { name: COMPARE_TEXTS.DISPLAY })).getByRole('img', {
      name: COMPARE_TEXTS.VIEWS[view],
    }),
  );

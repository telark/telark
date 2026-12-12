import React, { memo, useMemo } from 'react';
import { APP_ROUTES } from '../../../../constants';
import { useImages } from '../../../images';
import { HOME_BOX_ICONS, HOME_DASHBOARD_TEXTS as T } from '../../constants/dashboard';
import type { BreakdownItem, NoAccess } from '../../models';
import { inventoryBreakdown } from '../../utils/rows';
import { inventoryEmptyReason, summarizeInventory, toBoxState } from '../../utils/summary';
import BoxEmpty from '../display/BoxEmpty';
import SummaryBox from './SummaryBox';

const BOX = {
  title: T.INVENTORY.TITLE,
  icon: HOME_BOX_ICONS.INVENTORY,
  viewAllTo: APP_ROUTES.IMAGES,
} as const;

interface InventoryView {
  reason?: string;
  total?: number;
  breakdown?: BreakdownItem[];
}

// Mounted only with images read, so a viewer without it starts no inventory poller.
const LiveInventoryBox: React.FC = () => {
  const { inventory, loaded, error } = useImages();
  const view = useMemo((): InventoryView | null => {
    if (!inventory) return null;
    const reason = inventoryEmptyReason(inventory);
    if (reason) return { reason };
    const summary = summarizeInventory(inventory);
    return { total: summary.total, breakdown: inventoryBreakdown(summary) };
  }, [inventory]);

  // One SummaryBox in every state, so the box keeps its element when the data lands.
  return (
    <SummaryBox
      {...BOX}
      value={view?.total}
      breakdown={view?.breakdown}
      {...toBoxState(!loaded, error, view !== null)}
    >
      {view?.reason ? <BoxEmpty icon={BOX.icon}>{view.reason}</BoxEmpty> : null}
    </SummaryBox>
  );
};

const InventoryBox: React.FC<{ noAccess?: NoAccess }> = memo(({ noAccess }) =>
  noAccess ? <SummaryBox {...BOX} value={undefined} noAccess={noAccess} /> : <LiveInventoryBox />,
);

InventoryBox.displayName = 'InventoryBox';

export default InventoryBox;

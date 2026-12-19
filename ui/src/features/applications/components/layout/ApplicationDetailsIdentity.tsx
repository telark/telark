import React, { memo } from 'react';
import { DEFAULT_COLORS, FONT_WEIGHT } from '../../../../constants';
import { APPLICATION_DETAILS_TOOLBAR } from '../../constants/sectionLayout';
import ApplicationHealthIndicator from '../display/ApplicationHealthIndicator';
import type { Application } from '../../models';

const T = APPLICATION_DETAILS_TOOLBAR;

// Shrink is proportional to flex-basis x flex-shrink, so the meta absorbs the deficit before the
// name gives up any width, at any width.
const META_SHRINK_PRIORITY = 100000;

/** Keeps name and health in the sticky strip past the header; health gives way first. */
const ApplicationDetailsIdentity: React.FC<{ application: Application }> = memo(
  ({ application }) => {
    return (
      <div style={{ display: 'flex', alignItems: 'center', gap: T.IDENTITY_GAP_PX, minWidth: 0 }}>
        <span
          style={{
            fontSize: T.NAME_FONT_SIZE_PX,
            fontWeight: FONT_WEIGHT.BOLD,
            color: DEFAULT_COLORS.TEXT_PRIMARY,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
            // Lets the nowrap name shrink so its ellipsis engages.
            minWidth: 0,
            flexShrink: 1,
          }}
        >
          {application.displayName || application.name}
        </span>
        <span
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: T.IDENTITY_GAP_PX,
            fontSize: T.META_FONT_SIZE_PX,
            color: DEFAULT_COLORS.TEXT_MUTED,
            whiteSpace: 'nowrap',
            overflow: 'hidden',
            minWidth: 0,
            flexShrink: META_SHRINK_PRIORITY,
          }}
        >
          <ApplicationHealthIndicator status={application.health?.status} />
        </span>
      </div>
    );
  },
);

ApplicationDetailsIdentity.displayName = 'ApplicationDetailsIdentity';

export default ApplicationDetailsIdentity;

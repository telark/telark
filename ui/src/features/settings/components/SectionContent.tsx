import React, { memo } from 'react';
import type { SettingsSectionKey } from '../constants';
import { ProfileSectionContent } from '../sections/profile';
import { AppearanceSectionContent } from '../sections/appearance';
import { TimezoneSectionContent } from '../sections/timezone';
import { SecuritySectionContent } from '../sections/security';
import { AIInsightsSectionContent } from '../sections/aiInsights';
import { DiscoveryBehaviorSection, StorageSectionContent } from '../sections/insightsGovernance';
import { IdentityProviderSectionContent } from '../sections/identityProvider';
import { MyPermissionsSectionContent } from '../sections/myPermissions';
import { AboutSectionContent } from '../sections/about';
import { SETTINGS_CONSTANTS } from '../constants';
import { RegistryAccessSection, ScanningSection } from '../../images';

export interface SecuritySectionProps {
  onManagePasskeysClick: () => void;
}

interface SectionContentProps {
  sectionKey: SettingsSectionKey;
  securitySectionProps?: SecuritySectionProps;
}

const SectionContent: React.FC<SectionContentProps> = memo(
  ({ sectionKey, securitySectionProps }) => {
    switch (sectionKey) {
      case 'profile':
        return <ProfileSectionContent />;
      case 'appearance':
        return <AppearanceSectionContent />;
      case 'timezone':
        return <TimezoneSectionContent />;
      case 'security':
        return (
          <SecuritySectionContent
            onManagePasskeysClick={securitySectionProps?.onManagePasskeysClick}
          />
        );
      case 'aiInsights':
        return <AIInsightsSectionContent />;
      case 'discovery':
        return <DiscoveryBehaviorSection />;
      case 'storage':
        return <StorageSectionContent />;
      case 'images':
        return (
          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: SETTINGS_CONSTANTS.CONTENT.GAP_BETWEEN_CARDS,
            }}
          >
            <ScanningSection />
            <RegistryAccessSection />
          </div>
        );
      case 'identityProvider':
        return <IdentityProviderSectionContent />;
      case 'myPermissions':
        return <MyPermissionsSectionContent />;
      case 'about':
        return <AboutSectionContent />;
      default:
        return null;
    }
  },
);

SectionContent.displayName = 'SectionContent';

export default SectionContent;

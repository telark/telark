import React, { useCallback, useMemo, useState } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { DatabaseOutlined, DiffOutlined } from '@ant-design/icons';
import { Empty, Typography } from 'antd';
import type { AppDispatch, RootState } from '../../../../store';
import { SlideOutPanel, ExpandPanelButton } from '../../../../components/display/panels/slide-out';
import {
  DEFAULT_COLORS,
  EMPTY_CLASS,
  HAIRLINE,
  LIST_TOOLBAR,
  SPACING,
  FONT_SIZE,
  LINE_HEIGHT,
  RADIUS,
} from '../../../../constants';
import Toolbar from '../../../../components/display/toolbar/Toolbar';
import type { ToolbarConfig } from '../../../../interfaces/layout/toolbar';
import { APPLICATIONS_UI } from '../../constants/texts';
import { MIN_SNAPSHOTS_FOR_COMPARE } from '../../constants/sectionLayout';
import type { Application, ApplicationSnapshotSummary } from '../../models';
import {
  applicationSnapshotStableKey,
  mergeApplicationSnapshotSources,
} from '../../utils/mergeApplicationSnapshotSources';
import ApplicationSnapshotRow from '../snapshots/ApplicationSnapshotRow';
import SnapshotManifestView from '../snapshots/SnapshotManifestView';
import SnapshotCompareView from '../snapshots/SnapshotCompareView';
import { fetchSnapshotManifestThunk } from '../../store';
import { ACTION_PERMISSIONS, usePermission } from '../../../auth/hooks';

const PANEL_WIDTH = 650;
const PANEL_WIDTH_EXPANDED = 960;

export interface ManageSnapshotsPanelProps {
  open: boolean;
  onClose: () => void;
  detailSnapshots: Application['snapshots'];
}

interface SnapshotListProps {
  loading: boolean;
  error: string | null;
  snapshots: ApplicationSnapshotSummary[];
  compareMode: boolean;
  compareKeys: string[];
  onViewManifest: (summary: ApplicationSnapshotSummary) => void;
  onToggleCompare: (summary: ApplicationSnapshotSummary, checked: boolean) => void;
}

const SnapshotList: React.FC<SnapshotListProps> = ({
  loading,
  error,
  snapshots,
  compareMode,
  compareKeys,
  onViewManifest,
  onToggleCompare,
}) => {
  const snapUi = APPLICATIONS_UI.SECTIONS.SNAPSHOTS;
  if (loading) {
    return (
      <div
        // 10: matches the snapshot list's row gap, between SM and MD.
        style={{ display: 'grid', rowGap: 10 }}
      >
        {[0, 1, 2].map((i) => (
          <div
            key={i}
            style={{
              height: 44,
              borderRadius: RADIUS.MD,
              border: HAIRLINE.SURFACE_BORDER,
              background: DEFAULT_COLORS.SURFACE_HOVER,
            }}
          />
        ))}
      </div>
    );
  }
  if (snapshots.length === 0) {
    return error ? (
      <div style={{ fontSize: FONT_SIZE.MD, color: DEFAULT_COLORS.DANGER }}>{error}</div>
    ) : (
      <Empty
        className={EMPTY_CLASS.PANEL}
        image={false}
        description={
          <>
            <Typography.Title level={5}>{snapUi.EMPTY_TITLE}</Typography.Title>
            <Typography.Text>{snapUi.EMPTY_DESCRIPTION}</Typography.Text>
          </>
        }
      />
    );
  }
  return (
    <div className={compareMode ? LIST_TOOLBAR.BULK_SELECT_CLASS : undefined}>
      {snapshots.map((s, idx) => (
        <ApplicationSnapshotRow
          key={applicationSnapshotStableKey(s)}
          snapshot={s}
          showMarginBottom={idx < snapshots.length - 1}
          onViewManifest={onViewManifest}
          compareMode={compareMode}
          compareChecked={compareKeys.includes(applicationSnapshotStableKey(s))}
          compareDisabled={
            compareMode &&
            compareKeys.length >= 2 &&
            !compareKeys.includes(applicationSnapshotStableKey(s))
          }
          onToggleCompare={onToggleCompare}
        />
      ))}
    </div>
  );
};

const ManageSnapshotsPanel: React.FC<ManageSnapshotsPanelProps> = ({
  open,
  onClose,
  detailSnapshots,
}) => {
  const dispatch: AppDispatch = useDispatch();
  const { snapshots, snapshotsLoading, snapshotsError, snapshotManifests } = useSelector(
    (s: RootState) => s.applications,
  );

  const [expanded, setExpanded] = useState(false);
  const [activeManifestKey, setActiveManifestKey] = useState<string | null>(null);
  const [compareMode, setCompareMode] = useState(false);
  const [compareKeys, setCompareKeys] = useState<string[]>([]);
  const [compareViewOpen, setCompareViewOpen] = useState(false);
  const [wasOpen, setWasOpen] = useState(open);
  const snapUi = APPLICATIONS_UI.SECTIONS.SNAPSHOTS;
  const { viewSnapshotManifest } = ACTION_PERMISSIONS.applications;
  const canViewManifest = usePermission(
    viewSnapshotManifest.scope,
    viewSnapshotManifest.level,
    viewSnapshotManifest.deny,
  );

  // The panel stays mounted while closed, so each opening starts back on the list.
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setActiveManifestKey(null);
      setCompareMode(false);
      setCompareKeys([]);
      setCompareViewOpen(false);
    }
  }

  const mergedSnapshots = useMemo(
    () => mergeApplicationSnapshotSources(detailSnapshots, snapshots),
    [detailSnapshots, snapshots],
  );

  const manifestState = activeManifestKey ? snapshotManifests[activeManifestKey] : undefined;

  const activeRowTitle = useMemo(() => {
    if (!activeManifestKey) return '';
    const row = mergedSnapshots.find((s) => applicationSnapshotStableKey(s) === activeManifestKey);
    return row?.id ?? '';
  }, [activeManifestKey, mergedSnapshots]);

  const openManifest = useCallback(
    (summary: ApplicationSnapshotSummary) => {
      const manifestKey = applicationSnapshotStableKey(summary);
      setActiveManifestKey(manifestKey);
      void dispatch(
        fetchSnapshotManifestThunk({
          manifestKey,
          snapshotId: summary.id,
          namespace: summary.namespace,
          generation: summary.generation,
        }),
      );
    },
    [dispatch],
  );

  const selectedCompareSnapshots = useMemo(() => {
    if (compareKeys.length !== 2) return null;
    const a = mergedSnapshots.find((s) => applicationSnapshotStableKey(s) === compareKeys[0]);
    const b = mergedSnapshots.find((s) => applicationSnapshotStableKey(s) === compareKeys[1]);
    if (!a || !b) return null;
    return [a, b] as const;
  }, [compareKeys, mergedSnapshots]);

  const comparePair = useMemo(() => {
    if (!selectedCompareSnapshots) return null;
    const [a, b] = selectedCompareSnapshots;
    return a.generation <= b.generation ? ([a, b] as const) : ([b, a] as const);
  }, [selectedCompareSnapshots]);

  const fetchComparePair = useCallback(() => {
    for (const snap of comparePair ?? []) {
      void dispatch(
        fetchSnapshotManifestThunk({
          manifestKey: applicationSnapshotStableKey(snap),
          snapshotId: snap.id,
          namespace: snap.namespace,
          generation: snap.generation,
        }),
      );
    }
  }, [comparePair, dispatch]);

  const handleCompareClick = useCallback(() => {
    if (!compareMode) {
      setCompareMode(true);
      setCompareKeys([]);
      setCompareViewOpen(false);
      return;
    }
    if (!compareViewOpen && compareKeys.length === 2 && comparePair) {
      fetchComparePair();
      setCompareViewOpen(true);
      return;
    }
    setCompareMode(false);
    setCompareKeys([]);
    setCompareViewOpen(false);
  }, [compareKeys.length, compareMode, comparePair, compareViewOpen, fetchComparePair]);

  const handleBackFromCompare = useCallback(() => {
    setCompareViewOpen(false);
    setCompareMode(false);
    setCompareKeys([]);
  }, []);

  const handleToggleCompareRow = useCallback(
    (summary: ApplicationSnapshotSummary, checked: boolean) => {
      const key = applicationSnapshotStableKey(summary);
      setCompareKeys((prev) => {
        const set = new Set(prev);
        if (checked) {
          if (set.size >= 2) return Array.from(set);
          set.add(key);
        } else {
          set.delete(key);
        }
        return Array.from(set);
      });
    },
    [],
  );

  const manifestViewOpen = activeManifestKey != null;
  const canCompare = mergedSnapshots.length >= MIN_SNAPSHOTS_FOR_COMPARE;
  const headerToolbarConfig: ToolbarConfig = useMemo(() => {
    const buttons: ToolbarConfig['buttons'] = [];
    // The manifest reader replaces the list in place, so it needs a way back.
    if (manifestViewOpen) {
      buttons.push({
        key: 'backToSnapshots',
        label: snapUi.MANIFEST_BACK,
        icon: <DatabaseOutlined />,
        variant: 'ghost',
        onClick: () => setActiveManifestKey(null),
      });
      return { buttons };
    }
    // The compare view replaces the list, so only the way back applies here:
    // comparing again from inside a comparison has nothing to act on.
    if (compareViewOpen) {
      buttons.push({
        key: 'snapshots',
        label: snapUi.MANIFEST_BACK,
        icon: <DatabaseOutlined />,
        variant: 'ghost',
        onClick: handleBackFromCompare,
      });
      return { buttons };
    }
    // Nothing to compare against with a single snapshot, so the action is hidden
    // rather than shown disabled with no way to satisfy it.
    if (canCompare) {
      buttons.push({
        key: 'compare',
        label: snapUi.COMPARE,
        icon: <DiffOutlined />,
        variant: 'default',
        onClick: handleCompareClick,
        disabled: (compareMode && compareKeys.length === 1) || !canViewManifest,
        tooltip: canViewManifest ? undefined : snapUi.VIEW_MANIFEST_PERMISSION_DENIED_TOOLTIP,
      });
    }
    return { buttons };
  }, [
    canCompare,
    canViewManifest,
    compareKeys.length,
    compareMode,
    compareViewOpen,
    handleBackFromCompare,
    handleCompareClick,
    manifestViewOpen,
    snapUi,
  ]);

  let body = (
    <SnapshotList
      loading={snapshotsLoading}
      error={snapshotsError}
      snapshots={mergedSnapshots}
      compareMode={compareMode}
      compareKeys={compareKeys}
      onViewManifest={openManifest}
      onToggleCompare={handleToggleCompareRow}
    />
  );
  if (manifestViewOpen) {
    body = <SnapshotManifestView title={activeRowTitle} manifestState={manifestState} />;
  } else if (compareViewOpen && comparePair) {
    body = (
      <SnapshotCompareView
        left={comparePair[0]}
        right={comparePair[1]}
        leftState={snapshotManifests[applicationSnapshotStableKey(comparePair[0])]}
        rightState={snapshotManifests[applicationSnapshotStableKey(comparePair[1])]}
        onBack={handleBackFromCompare}
        onRetry={fetchComparePair}
      />
    );
  }
  const panelWidth = expanded ? PANEL_WIDTH_EXPANDED : PANEL_WIDTH;
  return (
    <SlideOutPanel
      open={open}
      onClose={onClose}
      title={APPLICATIONS_UI.CARD.ACTIONS.MANAGE_SNAPSHOTS}
      width={panelWidth}
      contentOnly
      headerExtra={
        <div style={{ display: 'inline-flex', alignItems: 'center', gap: SPACING.SM }}>
          <Toolbar config={headerToolbarConfig} />
          <ExpandPanelButton expanded={expanded} onToggle={() => setExpanded((p) => !p)} />
        </div>
      }
      formContent={
        <>
          {/* Visible, not a tooltip: it decides which snapshot undoes which change. */}
          {manifestViewOpen || compareViewOpen ? null : (
            <p
              style={{
                margin: `0 0 ${SPACING.MD}px`,
                fontSize: FONT_SIZE.MD,
                lineHeight: LINE_HEIGHT.BASE,
                color: DEFAULT_COLORS.TEXT_ON_SURFACE_MUTED,
              }}
            >
              {snapUi.GENERATION_MEANING}
            </p>
          )}
          {body}
        </>
      }
    />
  );
};

ManageSnapshotsPanel.displayName = 'ManageSnapshotsPanel';

export default ManageSnapshotsPanel;

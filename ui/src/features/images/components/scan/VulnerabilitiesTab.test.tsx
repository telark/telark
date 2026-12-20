import { useState } from 'react';
import { screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Endpoints } from '../../../../constants';
import {
  clickButton,
  mockEndpoint,
  mockServerError,
  permissionsSeed,
  renderApp,
} from '../../../../test';
import {
  buildImageRepository,
  buildImageVersion,
  buildScanCounts,
  buildScanFinding,
  buildScanSummary,
  buildScanTotals,
} from '../../../../test/factories/images';
import { SCAN_CONFIG, SCAN_TEXTS as T } from '../../constants/scan';
import type { ImageRepository } from '../../models/images';
import type { ScanCounts, ScanDiffGroup, ScanFinding, ScanSummary } from '../../models/scan';
import CompareSecurity from './CompareSecurity';
import VulnerabilitiesTab from './VulnerabilitiesTab';

const ON = { available: true, enabled: true };
const renderTab = (scan?: ScanSummary, scanning = ON, seed = permissionsSeed()) =>
  renderApp(
    <VulnerabilitiesTab
      repository={buildImageRepository({ versions: [buildImageVersion({ scan })], scanning })}
      onCompare={vi.fn()}
      onRefresh={vi.fn()}
    />,
    { seed },
  );

describe('vulnerabilities tab', () => {
  it.each([
    ['pending', undefined, T.STATES.PENDING.TITLE],
    [
      'failed',
      buildScanSummary({ state: 'failed', reason: 'timeout', findings: undefined }),
      T.STATES.FAILED.TITLE,
    ],
    [
      'unsupported',
      buildScanSummary({ state: 'unsupported', findings: undefined }),
      T.STATES.UNSUPPORTED.TITLE,
    ],
    [
      'skipped',
      buildScanSummary({ state: 'skipped', findings: undefined }),
      T.STATES.SKIPPED.TITLE,
    ],
    ['clean', buildScanSummary({ findings: buildScanTotals() }), T.STATES.CLEAN.TITLE],
  ])('tells a %s version apart', async (state, scan, title) => {
    renderTab(scan);

    expect(await screen.findByText(title)).toBeInTheDocument();
    expect(screen.queryAllByText(T.STATES.CLEAN.TITLE)).toHaveLength(state === 'clean' ? 1 : 0);
  });

  it.each([
    ['absent', { available: false, enabled: false }, T.STATES.ABSENT.TITLE],
    ['paused', { available: true, enabled: false }, T.STATES.PAUSED.TITLE],
  ])('says the scanner is %s', async (_case, scanning, title) => {
    renderTab(undefined, scanning);

    expect(await screen.findByText(title)).toBeInTheDocument();
  });

  it('reads every page of findings and links only those with an address', async () => {
    const read = mockEndpoint('discovery', Endpoints.IMAGES.SCAN_FINDINGS, {
      data: {
        digest: 'x',
        summary: buildScanSummary(),
        total: 501,
        offset: 0,
        items: [
          buildScanFinding({ id: 'CVE-1', url: 'https://example.com/1', score: 9 }),
          buildScanFinding({ id: 'CVE-2', url: '' }),
        ],
      } as never,
    });
    renderTab(buildScanSummary());

    expect((await screen.findAllByRole('link', { name: 'CVE-1' }))[0]).toHaveAttribute(
      'href',
      'https://example.com/1',
    );
    expect(screen.queryByRole('link', { name: 'CVE-2' })).not.toBeInTheDocument();
    expect(screen.getAllByRole('row', { name: /CVE-1 .* 9\.0 / })[0]).toBeInTheDocument();
    expect(
      screen.getAllByRole('row', { name: new RegExp(`CVE-2 .* ${T.NO_SCORE} `) })[0],
    ).toBeInTheDocument();
    expect(read.calls.map((call) => call.url.searchParams.get('offset'))).toEqual(['0', '500']);
  });

  it('names the source of a severity on its pill, only for a finding that has one', async () => {
    mockEndpoint('discovery', Endpoints.IMAGES.SCAN_FINDINGS, {
      data: {
        digest: 'x',
        summary: buildScanSummary(),
        total: 2,
        offset: 0,
        items: [
          buildScanFinding({ severity: 'LOW', severitySource: 'nvd' }),
          buildScanFinding({ severity: 'MEDIUM' }),
        ],
      } as never,
    });
    const { user } = renderTab(buildScanSummary());

    const pill = (await screen.findAllByRole('button', { name: T.SEVERITY.LOW }))[0];
    expect(screen.getAllByText(T.SEVERITY.MEDIUM)[0]).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: T.SEVERITY.MEDIUM })).not.toBeInTheDocument();
    await user.hover(pill);
    expect(await screen.findByRole('tooltip')).toHaveTextContent(T.SEVERITY_SOURCE('nvd'));
  });

  it('asks for a scan, and shows it running', async () => {
    const scan = mockEndpoint('discovery', Endpoints.IMAGES.SCAN, { ok: true }, { status: 202 });
    const { user } = renderTab();

    await clickButton(user, T.SCAN_NOW);

    expect(await screen.findByText(T.SCAN_REQUESTED)).toBeInTheDocument();
    expect(scan.calls).toHaveLength(1);
    expect(screen.getByText(T.SCANNING)).toBeInTheDocument();
  });

  it('says when the scanner does not answer, and offers the scan again', async () => {
    mockServerError('discovery', Endpoints.IMAGES.SCAN);
    const { user } = renderTab();

    await clickButton(user, T.SCAN_NOW);

    expect(await screen.findByText(T.SCAN_REQUEST_FAILED)).toBeInTheDocument();
    expect(await screen.findByText(T.SCAN_NOW)).toBeInTheDocument();
  });

  it('shows the reason the scanner gives when it refuses the scan', async () => {
    const REFUSAL = 'image scanning is paused in the settings';
    mockEndpoint('discovery', Endpoints.IMAGES.SCAN, { message: REFUSAL }, { status: 409 });
    const { user } = renderTab();

    await clickButton(user, T.SCAN_NOW);

    expect(await screen.findByText(REFUSAL)).toBeInTheDocument();
    expect(screen.queryByText(T.SCAN_REQUEST_FAILED)).not.toBeInTheDocument();
    expect(screen.queryByText(T.SCAN_REQUESTED)).not.toBeInTheDocument();
    expect(screen.getByText(T.SCAN_NOW)).toBeInTheDocument();
  });

  it('keeps the scan off for a reader', async () => {
    renderTab(undefined, ON, permissionsSeed('ReadOnly'));

    expect(await screen.findByRole('button', { name: new RegExp(T.SCAN_NOW) })).toBeDisabled();
  });
});

const CLEAN = buildScanSummary({ scannedAt: 100, findings: buildScanTotals() });
const RESCANNED = buildScanSummary({ scannedAt: 200, findings: buildScanTotals() });
const VERSION = buildImageVersion();
const repositoryAt = (scan: ScanSummary) =>
  buildImageRepository({ versions: [{ ...VERSION, scan }], scanning: ON });

// Stands in for the page, which reads the repository again when the tab asks.
const RefreshingTab = ({ onRefresh }: Readonly<{ onRefresh: () => void }>) => {
  const [repository, setRepository] = useState<ImageRepository>(repositoryAt(CLEAN));
  return (
    <VulnerabilitiesTab
      repository={repository}
      onCompare={vi.fn()}
      onRefresh={() => {
        onRefresh();
        setRepository(repositoryAt(RESCANNED));
      }}
    />
  );
};

describe('scan polling', () => {
  afterEach(() => vi.useRealTimers());

  it('looks for the new scan at each interval until it lands, then stops', async () => {
    mockEndpoint('discovery', Endpoints.IMAGES.SCAN, { ok: true }, { status: 202 });
    const read = mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: repositoryAt(CLEAN) as never,
    });
    const onRefresh = vi.fn();
    const { user } = renderApp(<RefreshingTab onRefresh={onRefresh} />);
    await screen.findByText(T.STATES.CLEAN.TITLE);
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });

    await clickButton(user, T.SCAN_NOW);
    await screen.findByText(T.SCANNING);
    expect(read.calls).toHaveLength(0);

    for (const calls of [1, 2]) {
      await vi.advanceTimersByTimeAsync(SCAN_CONFIG.SCAN_POLL_MS);
      await vi.waitFor(() => expect(read.calls).toHaveLength(calls));
    }
    expect(onRefresh).not.toHaveBeenCalled();
    expect(screen.getByText(T.SCANNING)).toBeInTheDocument();

    const landed = mockEndpoint('discovery', Endpoints.IMAGES.REPOSITORY, {
      data: repositoryAt(RESCANNED) as never,
    });
    await vi.advanceTimersByTimeAsync(SCAN_CONFIG.SCAN_POLL_MS);
    await vi.waitFor(() => expect(onRefresh).toHaveBeenCalledTimes(1));
    expect(await screen.findByText(T.SCAN_NOW)).toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(SCAN_CONFIG.SCAN_POLL_MS * 3);
    expect(read.calls).toHaveLength(2);
    expect(landed.calls).toHaveLength(1);
  });
});

const finding = (id: string): ScanFinding => buildScanFinding({ id, url: '' });
const group = (
  items: ScanFinding[],
  counts: Partial<ScanCounts> = {},
  total = items.length,
): ScanDiffGroup => ({ total, counts: buildScanCounts(counts), fixable: buildScanCounts(), items });

describe('compare security', () => {
  it('judges the after version by what it adds and resolves, and lists each group', async () => {
    const a = buildImageVersion({
      scan: buildScanSummary({ findings: buildScanTotals({ critical: 2, high: 1 }) }),
    });
    const b = buildImageVersion({
      scan: buildScanSummary({ findings: buildScanTotals({ high: 1 }) }),
    });
    const read = mockEndpoint('discovery', Endpoints.IMAGES.SCAN_DIFF, {
      data: {
        a: a.digest,
        b: b.digest,
        introduced: group([finding('CVE-NEW')], { high: 1 }),
        resolved: group([finding('CVE-OLD-1'), finding('CVE-OLD-2')], { critical: 2 }),
        unchanged: group([finding('CVE-KEPT')], {}, 3),
      } as never,
    });
    const { user } = renderApp(<CompareSecurity repository="repo" a={a} b={b} />);

    expect(await screen.findByText(T.COMPARE.SAFER)).toBeInTheDocument();
    expect(screen.getByText(T.COMPARE.SENTENCE(1, 2, 3))).toBeInTheDocument();
    expect(Object.fromEntries(read.calls[0].url.searchParams)).toEqual({
      name: 'repo',
      a: a.digest,
      b: b.digest,
    });
    expect(screen.getByText('CVE-NEW')).toBeInTheDocument();

    await user.click(screen.getByText(`${T.COMPARE.RESOLVED} 2`));
    expect(screen.getByText('CVE-OLD-1')).toBeInTheDocument();
    expect(screen.getByText('CVE-OLD-2')).toBeInTheDocument();
    expect(screen.queryByText('CVE-NEW')).not.toBeInTheDocument();

    await user.click(screen.getByText(`${T.COMPARE.UNCHANGED} 3`));
    expect(screen.getByText('CVE-KEPT')).toBeInTheDocument();
    expect(screen.getByText(T.COMPARE.CUT(1, 3))).toBeInTheDocument();
  });

  it('asks for no diff while a version has no scan', async () => {
    renderApp(
      <CompareSecurity
        repository="r"
        a={buildImageVersion({ scan: buildScanSummary() })}
        b={buildImageVersion()}
      />,
    );

    expect(await screen.findByText(T.COMPARE.NO_SCAN)).toBeInTheDocument();
  });
});

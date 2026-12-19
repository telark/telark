import { useEffect, useState } from 'react';
import { useSelector } from 'react-redux';
import logger from '../../../logging';
import { selectGlobalConfigState } from '../../globalconfig/store';
import { fetchAnalyzerRuntime, isAnalyzerNotInstalled } from '../clients/insights';
import { INSIGHTS_ERROR_MESSAGES } from '../constants/errors';
import type { AnalyzerRuntime } from '../models';

interface AnalyzerProbe {
  installed: boolean;
  runtime?: AnalyzerRuntime;
}

// One runtime read per page load, shared by every caller: whether the analyzer is installed
// doesn't change while the page is open. A failure other than "not installed" means it is down.
let probe: Promise<AnalyzerRuntime> | undefined;

const probeAnalyzer = (): Promise<AnalyzerRuntime> => {
  probe ??= fetchAnalyzerRuntime();
  return probe;
};

const probeFailed = (error: unknown): AnalyzerProbe => {
  if (isAnalyzerNotInstalled(error)) return { installed: false };
  logger.error(INSIGHTS_ERROR_MESSAGES.CLIENT.RUNTIME_FETCH_FAILED, error);
  return { installed: true };
};

// Tests start each case from a fresh page load.
export const resetAnalyzerProbe = (): void => {
  probe = undefined;
};

export interface AnalyzerStatus {
  // Undefined until known. False: the chart has no analyzer, so Insights can't be turned on.
  installed: boolean | undefined;
  // Whether Insights are on, undefined until known. Without settings read the GlobalConfig is
  // unreadable; the analyzer runtime says whether it is on.
  enabled: boolean | undefined;
}

export const useAnalyzerStatus = (): AnalyzerStatus => {
  const configEnabled = useSelector(selectGlobalConfigState).data?.ai?.enabled;
  const [read, setRead] = useState<AnalyzerProbe>();

  useEffect(() => {
    let canceled = false;
    probeAnalyzer()
      .then((runtime) => !canceled && setRead({ installed: true, runtime }))
      .catch((error: unknown) => !canceled && setRead(probeFailed(error)));
    return () => {
      canceled = true;
    };
  }, []);

  const installed = read?.installed;
  if (installed === false) return { installed, enabled: false };
  return { installed, enabled: configEnabled ?? read?.runtime?.enabled };
};

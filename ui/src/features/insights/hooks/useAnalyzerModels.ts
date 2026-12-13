import { useEffect, useState } from 'react';
import logger from '../../../logging';
import { fetchAnalyzerModels } from '../clients/insights';
import { INSIGHTS_ERROR_MESSAGES } from '../constants/errors';
import type { AnalyzerModels } from '../models';

// The model catalog for the Settings picker. `runtimeKey` changes when the runtime's state or model
// does (a pull that ended, a switch), which is when a model's installed flag or fit can change.
export function useAnalyzerModels(runtimeKey: string): AnalyzerModels | null {
  const [models, setModels] = useState<AnalyzerModels | null>(null);

  useEffect(() => {
    let canceled = false;
    fetchAnalyzerModels()
      .then((next) => {
        if (!canceled) setModels(next);
      })
      .catch((error: unknown) => {
        if (!canceled) logger.error(INSIGHTS_ERROR_MESSAGES.CLIENT.MODELS_FETCH_FAILED, error);
      });
    return () => {
      canceled = true;
    };
  }, [runtimeKey]);

  return models;
}

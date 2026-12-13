import { useCallback, useState } from 'react';
import type { PolicyEntry } from '../components/create';

/** A plan form's policies, seeded once, with one handler to set a policy's param values. */
export const usePlanPolicies = (initialPolicies: PolicyEntry[]) => {
  const [policies, setPolicies] = useState<PolicyEntry[]>(() => initialPolicies);

  const handlePolicyParamChange = useCallback((index: number, key: string, values: string[]) => {
    setPolicies((prev) =>
      prev.map((p, i) => (i === index ? { ...p, params: { ...p.params, [key]: values } } : p)),
    );
  }, []);

  return { policies, setPolicies, handlePolicyParamChange };
};

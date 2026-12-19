import { useState } from 'react';

/**
 * The ids assigned to `entity`, kept locally so a removal from its card shows at once; reset to
 * `refs` when another entity comes in.
 */
export const useLocalAssignedIds = (entity: object | null, refs: string[] | undefined) => {
  const [ids, setIds] = useState<string[]>(() => refs ?? []);
  const [prevEntity, setPrevEntity] = useState(entity);
  if (prevEntity !== entity) {
    setPrevEntity(entity);
    setIds(refs ?? []);
  }
  return [ids, setIds] as const;
};

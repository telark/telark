export const buildConfirmMessage = (action: string, resourceType?: string): string => {
  // The action doubles as the button label, so it can arrive capitalized ("Remove").
  const verb = action.toLowerCase();
  const prefix = resourceType
    ? `Are you sure you want to ${verb} ${resourceType} `
    : `Are you sure you want to ${verb} `;
  return prefix;
};

export const focusElement = (target: unknown): boolean => {
  if (!(target instanceof HTMLElement) || !target.isConnected) return false;
  target.focus();
  return true;
};

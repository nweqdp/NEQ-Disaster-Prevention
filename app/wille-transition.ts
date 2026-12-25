const timers = new WeakMap<HTMLElement, ReturnType<typeof setTimeout>>();

export function flashWilleTransition(target: HTMLElement, showLabel = false) {
  void showLabel;
  target.classList.remove('pgr-ui-entering');
  void target.offsetWidth;
  target.classList.add('pgr-ui-entering');
  const oldTimer = timers.get(target);
  if (oldTimer) clearTimeout(oldTimer);
  timers.set(target, setTimeout(() => target.classList.remove('pgr-ui-entering'), 360));
}

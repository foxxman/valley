import { useLayoutEffect, useRef } from 'react';

export function modified(event: KeyboardEvent) {
  return event.altKey || event.ctrlKey || event.metaKey || event.isComposing;
}

export function isEnter(code: string) {
  return code === 'Enter' || code === 'NumpadEnter';
}

// Only the current cell of a grid participates in Tab navigation. Re-read the
// controls on every Tab because a request can replace or disable any of them.
export function useDialogFocus<T extends HTMLElement>(active = true) {
  const ref = useRef<T>(null);
  useLayoutEffect(() => {
    const root = ref.current;
    if (!active || !root) return;
    const previous = document.activeElement;
    const controls = () => Array.from(root.querySelectorAll<HTMLElement>(
      'button:enabled, input:enabled, select:enabled, textarea:enabled, a[href], [tabindex]',
    )).filter(el => el.tabIndex >= 0 && !el.matches(':disabled') && !el.closest('[hidden], [inert]'));

    if (!root.contains(previous)) {
      const items = controls();
      (items.find(el => el.hasAttribute('data-entry')) ?? items[0] ?? root).focus();
    }
    function handle(event: KeyboardEvent) {
      if (modified(event)) return;
      if (event.repeat && isEnter(event.code)) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return;
      }
      if (event.code !== 'Tab') return;
      event.preventDefault();
      event.stopImmediatePropagation();
      const items = controls();
      const i = items.findIndex(item => item === document.activeElement);
      const next = event.shiftKey ? (i <= 0 ? items.length - 1 : i - 1) : (i + 1) % items.length;
      items[next]?.focus();
    }
    window.addEventListener('keydown', handle, true);
    return () => {
      window.removeEventListener('keydown', handle, true);
      if (previous instanceof window.HTMLElement && previous.isConnected) previous.focus();
    };
  }, [active]);
  return ref;
}

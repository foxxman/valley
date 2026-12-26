// Both axes navigate the same single-column recipe list.
export function craftKey(code: string, repeat: boolean, index: number, count: number) {
  switch (code) {
    case 'ArrowUp':
    case 'ArrowLeft':
      return index > 0 ? index - 1 : 'ignore';
    case 'ArrowDown':
    case 'ArrowRight':
      return index >= 0 && index + 1 < count ? index + 1 : 'ignore';
    case 'Enter':
    case 'NumpadEnter':
      return repeat || index < 0 ? 'ignore' : 'create';
    default:
      return null;
  }
}

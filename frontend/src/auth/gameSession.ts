import { logout, refresh } from './api';
import type { Player } from './types';

// The default access cookie lasts 15 minutes. A suspended tab or a shorter
// server TTL is also covered by the 401 path.
const renewAfter = 12 * 60_000;
const retryAfter = 30_000;

class GameSession {
  private timer?: number;
  private due = Date.now() + renewAfter;
  private pending?: Promise<boolean>;
  private stopped = false;
  private loggingOut = false;
  private revision = 0;

  constructor(
    private readonly playerId?: string,
    private readonly onExpired?: () => void,
  ) {}

  private schedule(delay: number) {
    if (!this.playerId || this.stopped) return;
    window.clearTimeout(this.timer);
    this.due = Date.now() + delay;
    this.timer = window.setTimeout(this.check, delay);
  }

  private check = () => {
    if (this.stopped || this.loggingOut || document.hidden) return;
    if (Date.now() >= this.due) {
      void this.renew().catch(() => this.schedule(retryAfter));
    } else {
      this.schedule(this.due - Date.now());
    }
  };

  start() {
    this.schedule(renewAfter);
    document.addEventListener('visibilitychange', this.check);
    window.addEventListener('online', this.check);
  }

  stop() {
    if (this.stopped) return;
    this.stopped = true;
    if (this.playerId) {
      window.clearTimeout(this.timer);
      document.removeEventListener('visibilitychange', this.check);
      window.removeEventListener('online', this.check);
    }
  }

  expire() {
    if (this.stopped || this.loggingOut) return;
    this.stop();
    this.onExpired?.();
  }

  private renew(): Promise<boolean> {
    if (this.pending) return this.pending;
    this.pending = refresh()
      .then((result) => {
        if (this.stopped || this.loggingOut) return false;
        if (!result.ok) {
          if (result.status !== 401) throw new Error(result.message);
          this.expire();
          return false;
        }
        if (!result.data?.id) throw new Error('Некорректный ответ сервера');
        if (this.playerId && result.data.id !== this.playerId) {
          this.expire();
          return false;
        }
        this.revision++;
        this.schedule(renewAfter);
        return true;
      })
      .finally(() => {
        this.pending = undefined;
      });
    return this.pending;
  }

  async signOut() {
    // Refresh rotates the cookie. Logout must revoke the new one if a
    // rotation was already underway, and must prevent any queued replay.
    this.loggingOut = true;
    try {
      await this.pending?.catch(() => false);
      const result = await logout();
      if (result.ok) this.stop();
      return result;
    } finally {
      this.loggingOut = false;
      if (!this.stopped) this.schedule(retryAfter);
    }
  }

  async request(url: string, init: RequestInit) {
    if (this.pending) await this.pending;
    if (this.stopped || this.loggingOut) throw new Error('Сессия завершена');
    const revision = this.revision;
    const send = () =>
      fetch(url, {
        ...init,
        credentials: 'include',
        signal: init.signal ?? AbortSignal.timeout(10_000),
      });

    // The server checks authentication before executing any game action.
    // Only an explicit rejection is safe to replay, including for POST.
    const first = await send();
    if (first.status !== 401 || this.stopped || this.loggingOut) return first;
    init.signal?.throwIfAborted();
    // A slower request may return its old 401 after another has renewed.
    if (revision === this.revision && !(await this.renew())) return first;
    if (this.stopped || this.loggingOut) return first;
    init.signal?.throwIfAborted();
    const second = await send();
    if (second.status === 401) this.expire();
    return second;
  }
}

let current = new GameSession();

export function watchSession(playerId: string, onExpired: () => void) {
  current.stop();
  const session = new GameSession(playerId, onExpired);
  current = session;
  session.start();
  return () => {
    session.stop();
    if (current === session) current = new GameSession();
  };
}

export function endSession() {
  return current.signOut();
}

export function gameFetch(url: string, init: RequestInit = {}) {
  return current.request(url, init);
}

// Browsers hide the HTTP status of failed WebSocket handshakes. Probe the
// authenticated endpoint instead of rotating a cookie on every network drop.
export async function canReconnect(selfId: string) {
  const session = current;
  const result = await session.request('/api/auth/me', { cache: 'no-store' });
  if (!result.ok) return false;
  const player: Player = await result.json();
  if (session !== current) return false;
  if (player.id !== selfId) session.expire();
  return player.id === selfId;
}

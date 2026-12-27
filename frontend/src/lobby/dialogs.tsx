import { useDialogFocus } from '../game/ui/dialogFocus';
import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { createGame, deleteGame, findGame, listMyGames } from '../games/api';
import { parseWorldSeed, worldSeedHint } from '../games/seed';
import type { Game } from '../games/types';
import { maxGameNameLength } from '../games/types';
import { gameErrorMessage } from '../games/messages';

type Closeable = {
  onClose: () => void;
};

export function CreateGameDialog({ onClose, onCreated }: Closeable & { onCreated: (game: Game) => void }) {
  const [name, setName] = useState('');
  const [seed, setSeed] = useState('');
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    const parsed = parseWorldSeed(seed);
    if (!parsed.ok) {
      setError(gameErrorMessage.invalid_seed);
      return;
    }
    setPending(true);
    setError('');
    const result = await createGame(name, parsed.seed);
    setPending(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    onCreated(result.data);
  }

  return (
    <Modal title="Создать мир" onClose={pending ? () => {} : onClose}>
      <form className="dialog-form" onSubmit={onSubmit}>
        <label>
          Название
          <input
            value={name}
            maxLength={maxGameNameLength}
            onChange={(event) => setName(event.target.value)}
            autoFocus
          />
        </label>
        <label>
          Сид
          <input
            value={seed}
            inputMode="numeric"
            maxLength={10}
            onChange={(event) => setSeed(event.target.value)}
          />
          <span className="field-hint">{worldSeedHint}</span>
        </label>
        {error ? <Alert text={error} /> : null}
        <DialogActions pending={pending} submitLabel="Создать и войти" onClose={onClose} />
      </form>
    </Modal>
  );
}

export function FindGameDialog({ onClose, onJoin }: Closeable & { onJoin: (game: Game) => void }) {
  const [id, setId] = useState('');
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);
  const [found, setFound] = useState<Game | null>(null);

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    setPending(true);
    setError('');
    setFound(null);
    const result = await findGame(id.trim());
    setPending(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    setFound(result.data);
  }

  return (
    <Modal title="Найти мир" onClose={onClose}>
      <form className="dialog-form" onSubmit={onSubmit}>
        <label>
          ID
          <input value={id} onChange={(event) => setId(event.target.value)} autoFocus />
        </label>
        {error ? <Alert text={error} /> : null}
        {found ? (
          <div role="status">
            <p>Мир найден!</p>
            <p>{found.name}</p>
            <p className="game-id">{found.id}</p>
            <button type="button" onClick={() => onJoin(found)}>
              Присоединиться
            </button>
          </div>
        ) : null}
        <DialogActions pending={pending} submitLabel="Поиск" onClose={onClose} />
      </form>
    </Modal>
  );
}

export function MyGamesDialog({
  onClose,
  onEnter,
  ownerId,
}: Closeable & {
  onEnter: (game: Game) => void;
  ownerId: string;
}) {
  const [target, setTarget] = useState<Game | null>(null);
  const [pending, setPending] = useState(false);
  const [games, setGames] = useState<Game[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    listMyGames().then((result) => {
      if (cancelled) {
        return;
      }
      if (!result.ok) {
        setError(result.message);
      } else {
        setGames(result.data);
      }
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  async function remove(game: Game) {
    if (pending || game.owner.id !== ownerId) return;
    setPending(true);
    setError('');
    const result = await deleteGame(game.id);
    setPending(false);
    if (!result.ok && result.code !== 'game_not_found') {
      setError(result.message);
      return;
    }
    setGames((current) => current.filter((item) => item.id !== game.id));
    setTarget(null);
  }

  if (target) {
    function cancel() {
      if (pending) return;
      setTarget(null);
      setError('');
    }
    return (
      <Modal key="confirm-delete" title="Удалить мир?" onClose={cancel}>
        <strong>{target.name}</strong>
        <span className="game-id">{target.id}</span>
        <p>Постройки и прогресс всех игроков в этом мире исчезнут навсегда.</p>
        {error && <Alert text={error} />}
        <div className="actions">
          <button autoFocus disabled={pending} onClick={cancel}>
            Отмена
          </button>
          <button className="danger" disabled={pending} onClick={() => void remove(target)}>
            {pending ? 'Удаляем…' : 'Удалить навсегда'}
          </button>
        </div>
      </Modal>
    );
  }

  return (
    <Modal title="Мои миры" onClose={onClose}>
      {loading ? <p>Загрузка…</p> : null}
      {error ? <Alert text={error} /> : null}
      {!loading && !error && games.length === 0 ? <p>У вас пока нет миров.</p> : null}
      <ul className="game-list">
        {games.map((game) => (
          <li key={game.id}>
            <div>
              <strong>{game.name}</strong>
              <span className="game-id">{game.id}</span>
            </div>
            <button type="button" onClick={() => onEnter(game)}>
              Войти
            </button>
            {game.owner.id === ownerId && (
              <button
                className="danger"
                aria-label={`Удалить мир ${game.name}`}
                onClick={() => setTarget(game)}
              >
                Удалить
              </button>
            )}
          </li>
        ))}
      </ul>
      <div className="actions">
        <button type="button" className="secondary" onClick={onClose}>
          Закрыть
        </button>
      </div>
    </Modal>
  );
}

function Modal({ title, onClose, children }: Closeable & { title: string; children: ReactNode }) {
  const dialog = useDialogFocus<HTMLElement>();
  useEffect(() => {
    function close(event: KeyboardEvent) {
      if (event.key === 'Escape') onClose();
    }
    window.addEventListener('keydown', close);
    return () => window.removeEventListener('keydown', close);
  }, [onClose]);

  return (
    <div className="modal-backdrop" role="presentation" onClick={onClose}>
      <section
        ref={dialog}
        className="panel"
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(event) => event.stopPropagation()}
      >
        <h2>{title}</h2>
        {children}
      </section>
    </div>
  );
}

function DialogActions({
  pending,
  submitLabel,
  onClose,
}: {
  pending: boolean;
  submitLabel: string;
  onClose: () => void;
}) {
  return (
    <div className="actions">
      <button type="submit" disabled={pending}>
        {submitLabel}
      </button>
      <button type="button" className="secondary" disabled={pending} onClick={onClose}>
        Закрыть
      </button>
    </div>
  );
}

function Alert({ text }: { text: string }) {
  return (
    <p className="form-error" role="alert">
      {text}
    </p>
  );
}

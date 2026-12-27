import { Backdrop } from '../app/Backdrop';
import { useLayoutEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useSession } from '../auth/session';
import type { Game } from '../games/types';
import { CreateGameDialog, FindGameDialog, MyGamesDialog } from './dialogs';

type Dialog = 'create' | 'find' | 'mine';

const menuAction = {
  create: 'Создать мир',
  find: 'Найти мир',
  mine: 'Мои миры',
} as const;

export function LobbyPage() {
  const { player, logout, error } = useSession();
  const navigate = useNavigate();
  const [dialog, setDialog] = useState<Dialog | null>(null);

  const launcher = useRef<HTMLButtonElement | null>(null);
  useLayoutEffect(() => {
    if (!dialog) launcher.current?.focus();
  }, [dialog]);

  function openDialog(next: Dialog, button: HTMLButtonElement) {
    launcher.current = button;
    setDialog(next);
  }

  function enterGame(next: Game) {
    navigate(`/play/${next.id}`);
  }

  return (
    <main className="screen">
      <Backdrop />
      <section className="panel" hidden={dialog !== null}>
        <h1 className="brand">Долина</h1>
        <strong className="greeting">Привет, {player?.login}!</strong>
        {error ? (
          <p className="form-error" role="alert">
            {error}
          </p>
        ) : null}
        <div className="menu">
          <button type="button" onClick={event => openDialog('create', event.currentTarget)}>
            {menuAction.create}
          </button>
          <button type="button" onClick={event => openDialog('find', event.currentTarget)}>
            {menuAction.find}
          </button>
          <button type="button" onClick={event => openDialog('mine', event.currentTarget)}>
            {menuAction.mine}
          </button>
          <button type="button" className="secondary" onClick={() => void logout()}>
            Выйти
          </button>
        </div>
      </section>
      {dialog === 'create' ? (
        <CreateGameDialog onClose={() => setDialog(null)} onCreated={enterGame} />
      ) : null}
      {dialog === 'find' ? <FindGameDialog onClose={() => setDialog(null)} onJoin={enterGame} /> : null}
      {dialog === 'mine' ? (
        <MyGamesDialog
          onClose={() => setDialog(null)}
          onEnter={enterGame}
          ownerId={player?.id ?? ''}
        />
      ) : null}
    </main>
  );
}

import { useEffect, useState } from 'react';
import { itemIconUrl } from '../inventory/icons';
import { useDialogFocus } from '../ui/dialogFocus';
import { PersonCard } from '../npc/PersonCard';
import { amounts, type Line, type Trade, type Command } from './types';

function summary(lines: Line[] = []) {
  return lines.map((x) => x.Name + ' × ' + x.Count).join(', ') || '—';
}

function Basket({
  title,
  stock,
  items = [],
  needs = [],
  change,
}: {
  title: string;
  stock?: Line[];
  items?: Line[];
  needs?: Line[];
  change?: (slug: string, n: number) => void;
}) {
  const [slug, setSlug] = useState('');
  const current = stock?.find((x) => x.Slug === slug) ?? stock?.[0];
  const icon = current && itemIconUrl(current.Icon);
  const wanted = amounts(needs);
  return (
    <section>
      <strong>{title}</strong>
      <p>{summary(items)}</p>
      {stock &&
        (!current ? (
          <small>Нет доступных вещей</small>
        ) : (
          <>
            <select aria-label={title} value={current.Slug} onChange={(e) => setSlug(e.target.value)}>
              {stock.map((x) => (
                <option key={x.Slug} value={x.Slug}>
                  {wanted[x.Slug] ? '★ ' : ''}
                  {x.Name} × {x.Count}
                </option>
              ))}
            </select>
            <form
              key={current.Slug + ':' + (amounts(items)[current.Slug] ?? 0)}
              onSubmit={(e) => {
                e.preventDefault();
                change?.(current.Slug, Number(new window.FormData(e.currentTarget).get('qty')));
              }}
            >
              {icon && <img alt="" width="28" height="28" src={icon} />}
              <input
                aria-label={'Количество · ' + title}
                name="qty"
                type="number"
                min={0}
                max={current.Count}
                required
                defaultValue={amounts(items)[current.Slug] ?? 1}
              />
              <button type="submit">Указать</button>
            </form>
          </>
        ))}
    </section>
  );
}
export function TradeModal({ trade: t, send }: { trade: Trade; send: (c: Command) => void }) {
  const [editing, setEditing] = useState(!t.npc);
  const [pending, setPending] = useState<Trade>();
  const locked = pending === t;
  const root = useDialogFocus<HTMLDivElement>(editing);
  function submit(c: Command) {
    if (!locked) {
      setPending(t);
      send(c);
    }
  }
  const close = () => send({ action: 'cancel' });
  useEffect(() => {
    if (!editing) return;
    function key(e: KeyboardEvent) {
      if (e.code === 'Escape' && !e.repeat) {
        e.preventDefault();
        close();
      }
    }
    window.addEventListener('keydown', key);
    return () => window.removeEventListener('keydown', key);
  });
  const wishes = t.needs?.length
    ? '«Ищу такие вещи» · ' + summary(t.needs) + '.'
    : '«Всего хватает, но можем договориться».';
  if (!editing && t.npc)
    return (
      <PersonCard
        npc={t.npc}
        close={close}
        invite={() => submit({ action: 'invite' })}
        exchange={() => setEditing(true)}
        wishes={wishes}
        goods={summary(t.goods)}
      />
    );
  function edit(side: 'give' | 'take', slug: string, n: number) {
    const c = { action: 'edit' as const, give: amounts(t.give), take: amounts(t.take) };
    if (n) c[side][slug] = n;
    else delete c[side][slug];
    submit(c);
  }
  const any = !!(t.give?.length || t.take?.length);
  const gift = t.give?.length && !t.take?.length;
  return (
    <div
      className="modal-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <div ref={root} className="panel barter" role="dialog" aria-modal="true" aria-labelledby="trade-title">
        <h2 id="trade-title">{t.name} · Обмен</h2>
        <div className="barter-body">
          {t.invitation ? (
            <p>Вас приглашают к обмену.</p>
          ) : t.waiting ? (
            <p>Ждём ответа на приглашение…</p>
          ) : (
            <>
              {t.goods && <p>{wishes}</p>}
              <div className="baskets">
                <Basket
                  title="Отдаю"
                  stock={t.stock}
                  items={t.give}
                  needs={t.needs}
                  change={(k, n) => edit('give', k, n)}
                />
                <Basket
                  title="Получаю"
                  stock={t.goods}
                  items={t.take}
                  change={(k, n) => edit('take', k, n)}
                />
              </div>
              <small>
                Выберите вещь и укажите количество. 0 убирает её из предложения.{' '}
                {t.goods
                  ? '★ — нужно собеседнику.'
                  : 'Каждый выбирает свои вещи. Изменения снимают готовность обоих.'}
              </small>
              <p role="status">
                {t.message ||
                  (t.goods
                    ? any
                      ? t.agrees === false
                        ? '«За это прошу больше».'
                        : gift
                          ? '«Спасибо за подарок!»'
                          : '«Договорились!»'
                      : 'Что предложите?'
                    : t.ready
                      ? 'Вы готовы. Ждём собеседника.'
                      : t.otherReady
                        ? 'Собеседник готов. Проверьте условия.'
                        : 'Ожидаем предложения.')}
              </p>
              {t.agrees === false && !!t.counter?.length && (
                <button
                  type="button"
                  disabled={locked}
                  onClick={() => submit({ action: 'edit', give: amounts(t.give), take: amounts(t.counter) })}
                >
                  Встречный вариант · получить {summary(t.counter)}
                </button>
              )}
            </>
          )}
        </div>
        <div className="actions">
          {t.invitation ? (
            <button
              type="button"
              className="primary"
              disabled={locked}
              onClick={() => submit({ action: 'join' })}
            >
              Принять приглашение
            </button>
          ) : (
            !t.waiting && (
              <button
                type="button"
                className="primary"
                disabled={locked || !any || t.agrees === false || t.ready}
                onClick={() => submit({ action: 'accept' })}
              >
                {gift
                  ? 'Подарить'
                  : !t.give?.length && any
                    ? 'Принять подарок'
                    : t.goods
                      ? 'Обменяться'
                      : 'Готов'}
              </button>
            )
          )}
          <button type="button" data-entry className="secondary" onClick={close}>
            Отмена · Esc
          </button>
        </div>
      </div>
    </div>
  );
}

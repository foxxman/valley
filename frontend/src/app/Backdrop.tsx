import { useEffect, useState } from 'react';

export function Backdrop() {
  const [paused, setPaused] = useState(
    () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false,
  );
  useEffect(() => {
    const media = window.matchMedia?.('(prefers-reduced-motion: reduce)');
    const update = () => setPaused(media.matches);
    media?.addEventListener('change', update);
    return () => media?.removeEventListener('change', update);
  }, []);
  return (
    <div className="valley" aria-hidden="true">
      {!paused && (
        <video muted autoPlay loop playsInline poster="/valley.png">
          <source src="/valley.webm" type="video/webm" />
          <source src="/valley.mp4" type="video/mp4" />
        </video>
      )}
    </div>
  );
}

export function WorldLoading({ progress }: { progress: number }) {
  return (
    <main className="screen loading">
      <Backdrop />
      <section className="panel">
        <h2 role="status">
          {progress < 30 ? 'Открываем мир…' : progress < 60 ? 'Загружаем карту…' : 'Рисуем долину…'}
        </h2>
        <progress max={100} value={progress} aria-label="Загрузка мира" />
      </section>
    </main>
  );
}

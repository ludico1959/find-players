// Formatação de datas em português, no fuso do aparelho.

const weekdayDay = new Intl.DateTimeFormat('pt-BR', {
  weekday: 'long',
  day: 'numeric',
  month: 'long',
});
const time = new Intl.DateTimeFormat('pt-BR', { hour: '2-digit', minute: '2-digit' });

/** Chave do dia (AAAA-MM-DD, no fuso local), usada para agrupar os jogos por data. */
export function dayKey(d: Date) {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** "Hoje", "Amanhã" ou "sábado, 28 de novembro". */
export function dayTitle(d: Date, now = new Date()) {
  const tomorrow = new Date(now);
  tomorrow.setDate(now.getDate() + 1);
  if (dayKey(d) === dayKey(now)) return 'Hoje';
  if (dayKey(d) === dayKey(tomorrow)) return 'Amanhã';
  const s = weekdayDay.format(d);
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** "19:00" */
export function formatTime(d: Date) {
  return time.format(d);
}

const shortDay = new Intl.DateTimeFormat('pt-BR', {
  weekday: 'short',
  day: '2-digit',
  month: '2-digit',
});

/** Os próximos `n` dias, a partir de hoje (meia-noite, fuso local). */
export function nextDays(n: number, from = new Date()) {
  const start = new Date(from.getFullYear(), from.getMonth(), from.getDate());
  return Array.from({ length: n }, (_, i) => {
    const d = new Date(start);
    d.setDate(start.getDate() + i);
    return d;
  });
}

/** Rótulo curto de um dia: "Hoje", "Amanhã" ou "sáb., 29/11". */
export function shortDayLabel(d: Date, now = new Date()) {
  const t = dayTitle(d, now);
  return t === 'Hoje' || t === 'Amanhã' ? t : shortDay.format(d);
}

/** Horários de meia em meia hora entre 06:00 e 22:30, no formato "HH:MM". */
export const TIME_SLOTS = Array.from({ length: 34 }, (_, i) => {
  const minutes = 6 * 60 + i * 30;
  return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;
});

/** "HH:MM" de uma data (fuso local). */
export function hhmm(d: Date) {
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

/** Junta um dia (AAAA-MM-DD) e um horário (HH:MM) numa data no fuso local. */
export function combine(day: string, time: string) {
  const [y, m, d] = day.split('-').map(Number);
  const [h, min] = time.split(':').map(Number);
  return new Date(y, m - 1, d, h, min);
}

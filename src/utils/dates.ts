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

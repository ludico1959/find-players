import type { Schemas } from '@/api/client';

type Event = Schemas['Event'];
type User = Schemas['User'];

/** Prazo para desistir: até 2 horas antes do início (regra da API). */
export const LEAVE_DEADLINE_MS = 2 * 60 * 60 * 1000;

/**
 * Por que o usuário não pode jogar este evento, ou null se pode.
 * Mesmas regras da API (que é quem decide de verdade): gênero aceito e categoria compatível.
 */
export function ineligibleReason(event: Event, user: User): string | null {
  if (event.gender === 'masculino' || event.gender === 'feminino') {
    if (event.gender !== user.gender) return `Este jogo é só para o gênero ${event.gender}.`;
  }
  if (!event.allowed_categories.includes(user.category)) {
    return `Este jogo aceita as categorias ${event.allowed_categories.join(', ')}; a sua é ${user.category}.`;
  }
  return null;
}

/** Vagas disponíveis para o usuário (no misto, as vagas são divididas por gênero). */
export function spotsFor(event: Event, user: User): number {
  if (event.gender === 'misto' && event.spots_left_by_gender) {
    return event.spots_left_by_gender[user.gender];
  }
  return event.spots_left;
}

const CATEGORIES = ['A', 'B', 'C', 'D', 'E'] as const;

/** Categorias aceitas num jogo: a dele, uma acima e uma abaixo (regra da API). */
export function allowedCategories(category: Schemas['Category']) {
  const i = CATEGORIES.indexOf(category);
  return CATEGORIES.slice(Math.max(0, i - 1), i + 2);
}

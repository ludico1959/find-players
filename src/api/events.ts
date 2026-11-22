import { api, type Schemas } from './client';

export type Event = Schemas['Event'];
export type Venue = Schemas['Venue'];
export type Category = Schemas['Category'];
export type EventGender = Schemas['EventGender'];

export type EventFilters = {
  /** Só jogos em que o usuário pode jogar (gênero e categoria compatíveis). */
  eligible?: boolean;
  category?: Category | null;
  gender?: EventGender | null;
  venueId?: string | null;
  /** Busca no local (nome, bairro, cidade) e na descrição. */
  q?: string;
};

// GET /events — jogos abertos dos próximos 31 dias (padrão da API), ordenados por data.
export function listEvents(f: EventFilters = {}) {
  const params = new URLSearchParams();
  if (f.eligible) params.set('eligible', 'true');
  if (f.category) params.set('category', f.category);
  if (f.gender) params.set('gender', f.gender);
  if (f.venueId) params.set('venue_id', f.venueId);
  if (f.q?.trim()) params.set('q', f.q.trim());
  const qs = params.toString();
  return api<Schemas['EventList']>('GET', '/events' + (qs ? `?${qs}` : ''));
}

// GET /venues — lista fechada de locais pré-cadastrados.
export async function listVenues() {
  return (await api<Schemas['VenueList']>('GET', '/venues')).venues;
}

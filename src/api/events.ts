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

export type EventDetails = Schemas['EventDetails'];

// GET /events/{id} — jogo com inscritos e lista de espera.
export function getEvent(id: string) {
  return api<EventDetails>('GET', `/events/${id}`);
}

// Inscrição e lista de espera do usuário logado.
export const joinEvent = (id: string) => api<Event>('POST', `/events/${id}/registrations`);
export const leaveEvent = (id: string) => api<void>('DELETE', `/events/${id}/registrations/me`);
export const joinWaitlist = (id: string) => api<Event>('POST', `/events/${id}/waitlist`);
export const leaveWaitlist = (id: string) => api<void>('DELETE', `/events/${id}/waitlist/me`);

// Só o organizador: remove um jogador (a vaga vai para a lista de espera).
export const removePlayer = (id: string, userId: string) =>
  api<Event>('DELETE', `/events/${id}/registrations/${userId}`);

export type CreateEventInput = Schemas['CreateEventRequest'];
export type EventInput = Schemas['EventInput'];

// Só o organizador: criar, editar e cancelar.
export const createEvent = (input: CreateEventInput) => api<Event>('POST', '/events', input);
export const updateEvent = (id: string, input: EventInput) =>
  api<Event>('PUT', `/events/${id}`, input);
export const cancelEvent = (id: string, reason: string | null) =>
  api<void>('DELETE', `/events/${id}`, { reason });

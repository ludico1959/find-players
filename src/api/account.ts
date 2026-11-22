import { api, type Schemas, type User } from './client';

export type MyEvents = Schemas['MyEvents'];
export type ProfileInput = Schemas['UpdateProfileRequest'];

// GET /me/events — jogos que criei, em que estou inscrito e em que estou na espera
// (próximos 31 dias, incluindo cancelados).
export const myEvents = () => api<MyEvents>('GET', '/me/events');

// PATCH /me — nome, gênero e categoria. A API recusa mudanças que deixem o jogador
// incompatível com algum jogo futuro em que está inscrito.
export const updateProfile = (input: ProfileInput) => api<User>('PATCH', '/me', input);

// PUT /me/password — devolve um token novo; os outros aparelhos precisam entrar de novo.
export const changePassword = (currentPassword: string, newPassword: string) =>
  api<Schemas['TokenResponse']>('PUT', '/me/password', {
    current_password: currentPassword,
    new_password: newPassword,
  });

// DELETE /me — exige a senha; cancela os jogos que criei, me tira dos jogos e anonimiza os dados.
export const deleteAccount = (password: string) => api<void>('DELETE', '/me', { password });

// POST /auth/password/forgot — envia um código de 6 dígitos (válido por 15 min) se o email
// existir. A resposta é a mesma exista o email ou não (não revela quem tem conta).
export const forgotPassword = (email: string) =>
  api<void>('POST', '/auth/password/forgot', { email });

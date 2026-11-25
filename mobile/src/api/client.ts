import { API_URL } from './config';
import type { components } from './schema';

// Tipos gerados a partir de api/openapi.yaml, na raiz do repositório (npm run api:types).
export type Schemas = components['schemas'];
export type User = Schemas['User'];
export type AuthResponse = Schemas['AuthResponse'];

type ApiErrorBody = Schemas['Error']['error'];

// Erro devolvido pela API: { error: { code, message, fields? } }.
// `code` é estável (ex.: "event_full") e serve para decidir o que mostrar;
// `fields` traz os erros de validação por campo do formulário.
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields?: Record<string, string>;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message);
    this.status = status;
    this.code = body.code;
    this.fields = body.fields;
  }
}

let token: string | null = null;
let onUnauthorized: (() => void) | null = null;

// Guarda o token JWT em memória para as próximas chamadas.
// Quem persiste o token (expo-secure-store) é a tela de login/sessão.
export function setToken(value: string | null) {
  token = value;
}

// Chamado quando a API responde 401 a uma requisição que levava token
// (token vencido ou sessão revogada). A sessão usa isso para voltar ao login.
export function setUnauthorizedHandler(handler: (() => void) | null) {
  onUnauthorized = handler;
}

/** Token atual (usado para abrir o WebSocket). */
export function getToken() {
  return token;
}

type Method = 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE';

export async function api<T>(method: Method, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = `Bearer ${token}`;

  let res: Response;
  try {
    res = await fetch(API_URL + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, {
      code: 'network_error',
      message: `Não foi possível conectar à API em ${API_URL}`,
    });
  }

  if (res.status === 204) return undefined as T;

  const data = await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && headers.Authorization) onUnauthorized?.();
    throw new ApiError(
      res.status,
      data?.error ?? { code: 'unknown_error', message: `Erro ${res.status}` },
    );
  }
  return data as T;
}

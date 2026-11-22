import {
  createContext,
  use,
  useCallback,
  useEffect,
  useMemo,
  useState,
  type PropsWithChildren,
} from 'react';

import {
  api,
  ApiError,
  setToken,
  setUnauthorizedHandler,
  type AuthResponse,
  type Schemas,
  type User,
} from '@/api/client';

import { getItem, setItem } from './storage';

const TOKEN_KEY = 'find-players.token';

export type RegisterInput = Schemas['RegisterRequest'];

type Session = {
  /** Usuário logado, ou null se não houver sessão. */
  user: User | null;
  /** true enquanto o app ainda está lendo o token salvo e conferindo com a API. */
  isLoading: boolean;
  signIn: (email: string, password: string) => Promise<void>;
  signUp: (input: RegisterInput) => Promise<void>;
  /** Redefine a senha com o código recebido por email e já entra no app. */
  resetPassword: (email: string, code: string, newPassword: string) => Promise<void>;
  signOut: () => Promise<void>;
  /** Atualiza os dados do usuário em memória (ex.: depois de editar o perfil). */
  setUser: (user: User) => void;
  /** Troca o token salvo (a API devolve um novo ao trocar a senha). */
  replaceToken: (token: string) => Promise<void>;
};

const SessionContext = createContext<Session | null>(null);

export function useSession() {
  const value = use(SessionContext);
  if (!value) throw new Error('useSession precisa estar dentro de <SessionProvider>');
  return value;
}

export function SessionProvider({ children }: PropsWithChildren) {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);

  const clear = useCallback(async () => {
    setToken(null);
    setUser(null);
    await setItem(TOKEN_KEY, null);
  }, []);

  const start = useCallback(async (res: AuthResponse) => {
    setToken(res.token);
    await setItem(TOKEN_KEY, res.token);
    setUser(res.user);
  }, []);

  // Ao abrir o app: se houver token salvo, confere com GET /me.
  // Token vencido ou revogado (ex.: senha trocada em outro aparelho) → volta para o login.
  useEffect(() => {
    let active = true;
    (async () => {
      const saved = await getItem(TOKEN_KEY);
      if (saved) {
        setToken(saved);
        try {
          const me = await api<User>('GET', '/me');
          if (active) setUser(me);
        } catch (e) {
          // Sem internet/API fora do ar: mantém o token e tenta de novo na próxima abertura.
          if (e instanceof ApiError && e.status === 401) await clear();
          else setToken(null);
        }
      }
      if (active) setIsLoading(false);
    })();
    return () => {
      active = false;
    };
  }, [clear]);

  // Qualquer chamada que receba 401 encerra a sessão.
  useEffect(() => {
    setUnauthorizedHandler(() => void clear());
    return () => setUnauthorizedHandler(null);
  }, [clear]);

  const value = useMemo<Session>(
    () => ({
      user,
      isLoading,
      signIn: async (email, password) =>
        start(await api<AuthResponse>('POST', '/auth/login', { email, password })),
      signUp: async (input) => start(await api<AuthResponse>('POST', '/auth/register', input)),
      resetPassword: async (email, code, newPassword) =>
        start(
          await api<AuthResponse>('POST', '/auth/password/reset', {
            email,
            code,
            new_password: newPassword,
          }),
        ),
      signOut: clear,
      setUser,
      replaceToken: async (token) => {
        setToken(token);
        await setItem(TOKEN_KEY, token);
      },
    }),
    [user, isLoading, start, clear],
  );

  return <SessionContext value={value}>{children}</SessionContext>;
}

import {
  createContext,
  use,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type PropsWithChildren,
} from 'react';

import { getToken, type Schemas } from '@/api/client';
import { WS_URL } from '@/api/config';
import { useSession } from '@/auth/session';

// Tempo real: uma conexão WebSocket por sessão (GET /ws), compartilhada pelas telas.
// Cada tela se inscreve no que precisa (todos os jogos ou alguns) e recebe as mudanças.

export type ChangeKind =
  | 'event_created'
  | 'event_updated'
  | 'event_cancelled'
  | 'player_joined'
  | 'player_left'
  | 'player_removed'
  | 'waitlist_joined'
  | 'waitlist_left'
  | 'waitlist_promoted';

export type EventChange = {
  type: 'event_changed';
  change: ChangeKind;
  actor_id: string;
  target_id: string;
  /** Jogo já atualizado (sem is_registered/is_waitlisted). */
  event: Omit<Schemas['Event'], 'is_registered' | 'is_waitlisted'>;
};

/** null = a conexão caiu e voltou: a tela deve recarregar tudo (pode ter perdido mudanças). */
type Listener = (change: EventChange | null) => void;
type Target = 'all' | string; // 'all' ou o id de um jogo

type Realtime = {
  connected: boolean;
  subscribe: (target: Target, listener: Listener) => () => void;
};

const RealtimeContext = createContext<Realtime | null>(null);

const MAX_BACKOFF_MS = 30_000;

function send(socket: WebSocket | null, msg: object) {
  if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(msg));
}
function subscribeMsg(socket: WebSocket | null, target: Target, type: 'subscribe' | 'unsubscribe') {
  send(socket, target === 'all' ? { type, all: true } : { type, event_ids: [target] });
}

export function RealtimeProvider({ children }: PropsWithChildren) {
  const { user } = useSession();
  const [connected, setConnected] = useState(false);
  const ws = useRef<WebSocket | null>(null);
  // Quantas telas usam cada alvo; e quem ouvir.
  const counts = useRef(new Map<Target, number>());
  const listeners = useRef(new Set<{ target: Target; fn: Listener }>());

  // Abre a conexão enquanto houver usuário logado; reconecta com espera crescente.
  const userId = user?.id;
  useEffect(() => {
    if (!userId) return;
    let stopped = false;
    let attempt = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let everConnected = false;

    function connect() {
      const token = getToken();
      if (!token || stopped) return;
      const socket = new WebSocket(`${WS_URL}?token=${encodeURIComponent(token)}`);
      ws.current = socket;

      socket.onopen = () => {
        attempt = 0;
        setConnected(true);
        // Refaz as inscrições (na primeira vez e depois de cada queda).
        for (const target of counts.current.keys()) subscribeMsg(socket, target, 'subscribe');
        // Depois de uma queda, as telas recarregam: mudanças podem ter sido perdidas.
        if (everConnected) for (const l of listeners.current) l.fn(null);
        everConnected = true;
      };
      socket.onmessage = (e) => {
        let msg: { type?: string };
        try {
          msg = JSON.parse(String(e.data));
        } catch {
          return;
        }
        if (msg.type !== 'event_changed') return;
        const change = msg as EventChange;
        for (const l of listeners.current) {
          if (l.target === 'all' || l.target === change.event.id) l.fn(change);
        }
      };
      socket.onclose = () => {
        if (ws.current === socket) ws.current = null;
        setConnected(false);
        if (stopped) return;
        // 1 s, 2 s, 4 s… até 30 s.
        const delay = Math.min(MAX_BACKOFF_MS, 1000 * 2 ** attempt++);
        timer = setTimeout(connect, delay);
      };
    }

    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      ws.current?.close();
      ws.current = null;
      setConnected(false);
    };
  }, [userId]);

  // Estável (só usa refs): as telas não se reinscrevem quando a conexão cai e volta.
  const subscribe = useCallback((target: Target, fn: Listener) => {
    const entry = { target, fn };
    listeners.current.add(entry);
    const n = counts.current.get(target) ?? 0;
    counts.current.set(target, n + 1);
    if (n === 0) subscribeMsg(ws.current, target, 'subscribe');
    return () => {
      listeners.current.delete(entry);
      const left = (counts.current.get(target) ?? 1) - 1;
      if (left > 0) counts.current.set(target, left);
      else {
        counts.current.delete(target);
        subscribeMsg(ws.current, target, 'unsubscribe');
      }
    };
  }, []);

  const value = useMemo<Realtime>(() => ({ connected, subscribe }), [connected, subscribe]);

  return <RealtimeContext value={value}>{children}</RealtimeContext>;
}

export function useRealtime() {
  const value = use(RealtimeContext);
  if (!value) throw new Error('useRealtime precisa estar dentro de <RealtimeProvider>');
  return value;
}

/**
 * Chama `onChange` quando um jogo muda (ou qualquer jogo, com 'all').
 * `onChange(null)` = a conexão voltou depois de cair: recarregue a tela.
 * Use `target = null` para não se inscrever (ex.: enquanto o id ainda não é conhecido).
 */
export function useEventChanges(target: Target | null, onChange: Listener) {
  const { subscribe } = useRealtime();
  const handler = useRef(onChange);
  useEffect(() => {
    handler.current = onChange;
  });
  useEffect(() => {
    if (!target) return;
    return subscribe(target, (c) => handler.current(c));
  }, [target, subscribe]);
}

/** Recarrega a tela quando algo muda, juntando mudanças seguidas numa só recarga (300 ms). */
export function useLiveReload(target: Target | null, reload: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  useEventChanges(target, () => {
    clearTimeout(timer.current);
    timer.current = setTimeout(reload, 300);
  });
}

/** Texto curto para avisar o que mudou num jogo (null = não avisar). */
export function describeChange(c: EventChange, myId: string): string | null {
  // Na promoção, o "ator" é quem saiu da lista de espera e entrou no jogo.
  if (c.change === 'waitlist_promoted') {
    return c.actor_id === myId
      ? 'Abriu uma vaga e você entrou no jogo!'
      : 'Um jogador da lista de espera entrou no jogo.';
  }
  if (c.actor_id === myId) return null; // foi o próprio usuário
  const aboutMe = c.target_id === myId;
  switch (c.change) {
    case 'player_joined':
      return 'Um jogador entrou no jogo.';
    case 'player_left':
      return 'Um jogador saiu do jogo.';
    case 'player_removed':
      return aboutMe
        ? 'O organizador removeu você deste jogo.'
        : 'O organizador removeu um jogador.';
    case 'waitlist_joined':
      return 'Alguém entrou na lista de espera.';
    case 'waitlist_left':
      return 'Alguém saiu da lista de espera.';
    case 'event_updated':
      return 'O organizador alterou o jogo.';
    case 'event_cancelled':
      return 'O jogo foi cancelado.';
    default:
      return null;
  }
}

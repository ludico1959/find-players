import { router, usePathname } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Platform, Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { myEvents } from '@/api/account';
import { useSession } from '@/auth/session';
import { MaxContentWidth, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { shortDayLabel, formatTime } from '@/utils/dates';

import { useEventChanges, type EventChange } from './realtime';

// Avisos dentro do app (no lugar das notificações push): uma faixa no topo de qualquer tela
// quando algo acontece num jogo que envolve o usuário. Só funciona com o app aberto.

type Notice = { key: number; eventId: string; text: string };

const SHOW_MS = 6000;

function when(c: EventChange) {
  const d = new Date(c.event.starts_at);
  return `${shortDayLabel(d).toLowerCase()} às ${formatTime(d)}`;
}

/** Texto do aviso, ou null se a mudança não interessa a este usuário. */
function noticeFor(c: EventChange, myId: string, involved: Set<string>): string | null {
  const ev = c.event;
  const mine = ev.creator.id === myId;
  const inIt = involved.has(ev.id);
  const count = `(${ev.registered_count}/${ev.max_players})`;

  // Mudanças sobre o próprio usuário (feitas por outra pessoa).
  if (c.change === 'waitlist_promoted' && c.actor_id === myId) {
    return `Abriu uma vaga! Você entrou no jogo de ${when(c)}.`;
  }
  if (c.change === 'player_removed' && c.target_id === myId) {
    return `O organizador removeu você do jogo de ${when(c)}.`;
  }
  if (c.actor_id === myId) return null; // ações do próprio usuário não geram aviso

  // Jogos em que estou inscrito ou na espera (e não organizo).
  if (inIt && !mine) {
    if (c.change === 'event_cancelled') {
      return `O jogo de ${when(c)} foi cancelado${ev.cancel_reason ? `: ${ev.cancel_reason}` : '.'}`;
    }
    if (c.change === 'event_updated') return `O organizador alterou o jogo de ${when(c)}.`;
    return null;
  }

  // Jogos que eu organizo.
  if (mine) {
    switch (c.change) {
      case 'player_joined':
        return `Um jogador entrou no seu jogo de ${when(c)} ${count}.`;
      case 'player_left':
        return `Um jogador saiu do seu jogo de ${when(c)} ${count}.`;
      case 'waitlist_promoted':
        return `Um jogador da lista de espera entrou no seu jogo de ${when(c)} ${count}.`;
      case 'waitlist_joined':
        return `Alguém entrou na lista de espera do seu jogo de ${when(c)}.`;
    }
  }
  return null;
}

export function InAppNotifications() {
  const { user } = useSession();
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const pathname = usePathname();
  const [queue, setQueue] = useState<Notice[]>([]);
  const involved = useRef(new Set<string>());
  const seq = useRef(0);

  // Jogos em que estou inscrito ou na lista de espera (para saber o que me interessa).
  const refreshInvolved = useCallback(async () => {
    try {
      const m = await myEvents();
      involved.current = new Set([...m.joined, ...m.waitlisted].map((e) => e.id));
    } catch {
      // sem conexão: mantém a lista anterior
    }
  }, []);

  const userId = user?.id;
  useEffect(() => {
    if (userId) refreshInvolved();
  }, [userId, refreshInvolved]);

  useEventChanges(userId ? 'all' : null, (c) => {
    if (!userId) return;
    // Conexão voltou, ou eu mesmo entrei/saí/fui promovido/removido: atualiza meus jogos.
    if (!c || c.actor_id === userId || c.target_id === userId) refreshInvolved();
    if (!c) return;
    const text = noticeFor(c, userId, involved.current);
    // Quem já está na tela do jogo vê o aviso lá mesmo.
    if (!text || pathname === `/evento/${c.event.id}`) return;
    setQueue((q) => [...q, { key: ++seq.current, eventId: c.event.id, text }].slice(-3));
  });

  // Mostra um aviso por vez; cada um some sozinho depois de alguns segundos.
  const current = queue[0];
  useEffect(() => {
    if (!current) return;
    const t = setTimeout(() => setQueue((q) => q.slice(1)), SHOW_MS);
    return () => clearTimeout(t);
  }, [current]);

  if (!current) return null;

  // No navegador a barra de abas fica no topo; o aviso aparece logo abaixo dela.
  const top = Platform.OS === 'web' ? 76 : insets.top + Spacing.two;

  return (
    <View pointerEvents="box-none" style={[styles.wrap, { top }]}>
      <View
        accessibilityRole="alert"
        aria-live="polite"
        style={[styles.toast, { backgroundColor: theme.primary }]}>
        <Pressable
          accessibilityRole="link"
          accessibilityLabel={`${current.text} Abrir o jogo.`}
          style={styles.flex}
          onPress={() => {
            setQueue((q) => q.slice(1));
            router.push({ pathname: '/evento/[id]', params: { id: current.eventId } });
          }}>
          <Text style={styles.text}>{current.text}</Text>
          <Text style={styles.hint}>Toque para ver o jogo</Text>
        </Pressable>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Fechar aviso"
          hitSlop={12}
          onPress={() => setQueue((q) => q.slice(1))}>
          <Text style={styles.close}>×</Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {
    position: 'absolute',
    left: 0,
    right: 0,
    alignItems: 'center',
    paddingHorizontal: Spacing.three,
    zIndex: 1000,
    elevation: 10,
  },
  toast: {
    width: '100%',
    maxWidth: MaxContentWidth,
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Spacing.three,
    paddingVertical: Spacing.three,
    paddingHorizontal: Spacing.three,
    shadowColor: '#000',
    shadowOpacity: 0.2,
    shadowRadius: 8,
    shadowOffset: { width: 0, height: 2 },
  },
  flex: { flex: 1, gap: Spacing.half },
  text: { color: '#FFFFFF', fontSize: 15, fontWeight: 700 },
  hint: { color: '#FFFFFF', fontSize: 13, opacity: 0.9 },
  close: { color: '#FFFFFF', fontSize: 24, fontWeight: 700, lineHeight: 26 },
});

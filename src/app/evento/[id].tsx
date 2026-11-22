import { router, Stack, useCanGoBack, useFocusEffect, useLocalSearchParams } from 'expo-router';
import { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';

import {
  getEvent,
  joinEvent,
  joinWaitlist,
  leaveEvent,
  leaveWaitlist,
  cancelEvent,
  removePlayer,
  type EventDetails,
} from '@/api/events';
import type { User } from '@/api/client';
import { useSession } from '@/auth/session';
import { describeError, FormError } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { genderLabel } from '@/constants/labels';
import { MaxContentWidth, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { describeChange, useEventChanges } from '@/realtime/realtime';
import { confirm } from '@/utils/confirm';
import { dayTitle, formatTime } from '@/utils/dates';
import { ineligibleReason, LEAVE_DEADLINE_MS, spotsFor } from '@/utils/eligibility';

// Detalhes do jogo: informações, inscritos, lista de espera e as ações do usuário.
export default function EventScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { user } = useSession();
  const theme = useTheme();
  const canGoBack = useCanGoBack();

  const [event, setEvent] = useState<EventDetails | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  const load = useCallback(async () => {
    try {
      setEvent(await getEvent(id));
      setLoadError(null);
    } catch (e) {
      setLoadError(describeError(e).message);
    }
  }, [id]);

  useFocusEffect(
    useCallback(() => {
      load();
    }, [load]),
  );

  // Tempo real: quando este jogo muda (alguém entra, sai, edita…), recarrega e avisa por 5 s.
  const [live, setLive] = useState<string | null>(null);
  useEventChanges(id, (change) => {
    const msg = change && user ? describeChange(change, user.id) : null;
    if (msg) setLive(msg);
    load();
  });
  useEffect(() => {
    if (!live) return;
    const t = setTimeout(() => setLive(null), 5000);
    return () => clearTimeout(t);
  }, [live]);

  // Executa uma ação (entrar, sair…) e recarrega o jogo, mostrando o erro da API se houver.
  async function run(action: () => Promise<unknown>) {
    setBusy(true);
    setActionError(null);
    try {
      await action();
    } catch (e) {
      setActionError(describeError(e).message);
    }
    await load();
    setBusy(false);
  }

  async function refresh() {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  }

  // Aberto por link direto (sem tela anterior): mostra um botão para ir aos jogos.
  const header = (
    <Stack.Screen
      options={{
        headerLeft: canGoBack
          ? undefined
          : () => (
              <Pressable
                accessibilityRole="button"
                onPress={() => router.replace('/')}
                hitSlop={8}
                style={styles.headerLeft}>
                <ThemedText type="smallBold" themeColor="primary">
                  ‹ Jogos
                </ThemedText>
              </Pressable>
            ),
      }}
    />
  );

  if (!event || !user) {
    return (
      <View style={[styles.center, { backgroundColor: theme.background }]}>
        {header}
        {loadError ? (
          <>
            <ThemedText themeColor="danger">{loadError}</ThemedText>
            <Button title="Tentar de novo" variant="outline" onPress={load} />
          </>
        ) : (
          <ActivityIndicator color={theme.primary} />
        )}
      </View>
    );
  }

  const start = new Date(event.starts_at);
  const isOrganizer = event.creator.id === user.id;

  return (
    <ScrollView
      style={{ backgroundColor: theme.background }}
      contentContainerStyle={styles.scroll}
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={refresh} colors={[theme.primary]} />
      }>
      {header}
      <View style={styles.content}>
        {event.status === 'cancelled' && (
          <View style={[styles.banner, { backgroundColor: theme.danger }]}>
            <Text style={styles.bannerTitle}>Jogo cancelado</Text>
            {event.cancel_reason && <Text style={styles.bannerText}>{event.cancel_reason}</Text>}
          </View>
        )}

        {/* Quando e onde */}
        <View>
          <ThemedText type="smallBold" themeColor="primary">
            {dayTitle(start)} · {formatTime(start)}
          </ThemedText>
          <ThemedText type="subtitle" style={styles.venue}>
            {event.venue.name}
          </ThemedText>
          <ThemedText themeColor="textSecondary">
            {event.venue.address} · {event.venue.neighborhood}, {event.venue.city}
          </ThemedText>
        </View>

        <View style={[styles.card, { backgroundColor: theme.backgroundElement }]}>
          <Info
            label="Categoria"
            value={`${event.category} (aceita ${event.allowed_categories.join(', ')})`}
          />
          <Info label="Gênero" value={genderLabel(event.gender)} />
          <Info label="Vagas" value={spotsText(event)} />
          <Info
            label="Organizador"
            value={isOrganizer ? `${event.creator.name} (você)` : event.creator.name}
          />
          {event.description && <Info label="Descrição" value={event.description} />}
        </View>

        {/* O que o usuário pode fazer */}
        {live && (
          <View
            accessibilityRole="alert"
            aria-live="polite"
            style={[styles.live, { backgroundColor: theme.primary }]}>
            <Text style={styles.liveText}>{live}</Text>
          </View>
        )}
        <FormError message={actionError} />
        <Actions event={event} user={user} busy={busy} run={run} />
        {isOrganizer && event.status === 'open' && start > new Date() && (
          <OrganizerActions event={event} busy={busy} run={run} />
        )}

        {/* Inscritos */}
        <Section title={`Inscritos (${event.registered_count} de ${event.max_players})`}>
          {event.participants.length === 0 && <Empty text="Ninguém inscrito ainda." />}
          {event.participants.map((p) => (
            <Person
              key={p.user_id}
              name={p.user_id === user.id ? `${p.name} (você)` : p.name}
              detail={`${genderLabel(p.gender)} · Cat. ${p.category}${p.user_id === event.creator.id ? ' · organizador' : ''}`}
              action={
                isOrganizer &&
                p.user_id !== user.id &&
                event.status === 'open' &&
                start > new Date()
                  ? {
                      label: 'Remover',
                      onPress: async () => {
                        if (
                          await confirm(
                            'Remover jogador',
                            `Remover ${p.name} deste jogo? A vaga vai para a lista de espera.`,
                            'Remover',
                          )
                        ) {
                          run(() => removePlayer(event.id, p.user_id));
                        }
                      },
                    }
                  : undefined
              }
            />
          ))}
        </Section>

        {/* Lista de espera */}
        {(event.waitlist.length > 0 || event.spots_left === 0) && (
          <Section title={`Lista de espera (${event.waitlist_count})`}>
            {event.waitlist.length === 0 && <Empty text="Ninguém na lista de espera." />}
            {event.waitlist.map((w) => (
              <Person
                key={w.user_id}
                name={`${w.position}º · ${w.user_id === user.id ? `${w.name} (você)` : w.name}`}
                detail={`${genderLabel(w.gender)} · Cat. ${w.category}`}
              />
            ))}
          </Section>
        )}
      </View>
    </ScrollView>
  );
}

function spotsText(event: EventDetails) {
  if (event.gender === 'misto' && event.spots_left_by_gender) {
    const { masculino, feminino } = event.spots_left_by_gender;
    return `${event.spots_left} de ${event.max_players} livres (${masculino} masc., ${feminino} fem.)`;
  }
  return event.spots_left === 0
    ? `Lotado (${event.max_players} jogadores)`
    : `${event.spots_left} de ${event.max_players} livres`;
}

// Botão principal conforme a situação do usuário no jogo.
function Actions({
  event,
  user,
  busy,
  run,
}: {
  event: EventDetails;
  user: User;
  busy: boolean;
  run: (action: () => Promise<unknown>) => void;
}) {
  const start = new Date(event.starts_at);
  const now = new Date();

  if (event.status === 'cancelled') return null;
  if (start <= now) return <Note text="Este jogo já começou." />;

  if (event.is_registered) {
    const tooLate = start.getTime() - now.getTime() < LEAVE_DEADLINE_MS;
    return (
      <View style={styles.actions}>
        <Note text="Você está inscrito neste jogo." tone="success" />
        {tooLate ? (
          <Note text="Não dá mais para sair: o prazo é até 2 horas antes do início." />
        ) : (
          <Button
            title="Sair do jogo"
            variant="outline"
            loading={busy}
            onPress={async () => {
              if (
                await confirm(
                  'Sair do jogo',
                  'Sua vaga vai para o primeiro da lista de espera.',
                  'Sair',
                )
              ) {
                run(() => leaveEvent(event.id));
              }
            }}
          />
        )}
      </View>
    );
  }

  if (event.is_waitlisted) {
    const pos = event.waitlist.find((w) => w.user_id === user.id)?.position;
    return (
      <View style={styles.actions}>
        <Note
          text={`Você está na lista de espera${pos ? ` (${pos}º)` : ''}. Se abrir uma vaga, você entra automaticamente e recebe uma notificação.`}
          tone="warning"
        />
        <Button
          title="Sair da lista de espera"
          variant="outline"
          loading={busy}
          onPress={() => run(() => leaveWaitlist(event.id))}
        />
      </View>
    );
  }

  const reason = ineligibleReason(event, user);
  if (reason) return <Note text={reason} />;

  if (spotsFor(event, user) > 0) {
    return (
      <Button
        title="Entrar no jogo"
        variant="accent"
        loading={busy}
        onPress={() => run(() => joinEvent(event.id))}
      />
    );
  }
  return (
    <View style={styles.actions}>
      <Note text="Não há vaga para você agora." />
      <Button
        title="Entrar na lista de espera"
        loading={busy}
        onPress={() => run(() => joinWaitlist(event.id))}
      />
    </View>
  );
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <View style={styles.info}>
      <ThemedText type="small" themeColor="textSecondary">
        {label}
      </ThemedText>
      <ThemedText type="smallBold">{value}</ThemedText>
    </View>
  );
}

// Organizador: editar o jogo ou cancelar (com motivo opcional, enviado aos inscritos).
function OrganizerActions({
  event,
  busy,
  run,
}: {
  event: EventDetails;
  busy: boolean;
  run: (action: () => Promise<unknown>) => void;
}) {
  const [cancelling, setCancelling] = useState(false);
  const [reason, setReason] = useState('');

  return (
    <View style={styles.actions}>
      <ThemedText type="smallBold">Você organiza este jogo</ThemedText>
      <Button
        title="Editar jogo"
        variant="outline"
        disabled={busy}
        onPress={() => router.push({ pathname: '/editar-jogo/[id]', params: { id: event.id } })}
      />
      {!cancelling ? (
        <Button
          title="Cancelar jogo"
          variant="outline"
          disabled={busy}
          onPress={() => setCancelling(true)}
        />
      ) : (
        <View style={styles.actions}>
          <TextField
            label="Motivo do cancelamento (opcional)"
            value={reason}
            onChangeText={setReason}
            placeholder="Ex.: previsão de chuva forte"
            maxLength={200}
            hint="Inscritos e lista de espera recebem uma notificação."
          />
          <Button
            title="Confirmar cancelamento"
            variant="danger"
            loading={busy}
            onPress={() => run(() => cancelEvent(event.id, reason.trim() || null))}
          />
          <Button
            title="Voltar"
            variant="outline"
            disabled={busy}
            onPress={() => setCancelling(false)}
          />
        </View>
      )}
    </View>
  );
}

function Note({ text, tone }: { text: string; tone?: 'success' | 'warning' }) {
  const theme = useTheme();
  const color = tone ? theme[tone] : theme.textSecondary;
  return (
    <View style={[styles.note, { borderColor: color }]}>
      <Text style={[styles.noteText, { color: tone ? color : theme.text }]}>{text}</Text>
    </View>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <View style={styles.section}>
      <ThemedText type="smallBold">{title}</ThemedText>
      {children}
    </View>
  );
}

function Empty({ text }: { text: string }) {
  return (
    <ThemedText type="small" themeColor="textSecondary">
      {text}
    </ThemedText>
  );
}

function Person({
  name,
  detail,
  action,
}: {
  name: string;
  detail: string;
  action?: { label: string; onPress: () => void };
}) {
  const theme = useTheme();
  return (
    <View style={[styles.person, { borderColor: theme.border }]}>
      <View style={styles.flex}>
        <ThemedText type="smallBold">{name}</ThemedText>
        <ThemedText type="small" themeColor="textSecondary">
          {detail}
        </ThemedText>
      </View>
      {action && (
        <Pressable accessibilityRole="button" onPress={action.onPress} hitSlop={8}>
          <ThemedText type="smallBold" themeColor="danger">
            {action.label}
          </ThemedText>
        </Pressable>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  headerLeft: { paddingHorizontal: Spacing.three },
  center: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: Spacing.three,
    padding: Spacing.four,
  },
  scroll: { padding: Spacing.four, paddingBottom: Spacing.six },
  content: { width: '100%', maxWidth: MaxContentWidth, alignSelf: 'center', gap: Spacing.four },
  banner: { borderRadius: Spacing.three, padding: Spacing.three, gap: Spacing.one },
  live: {
    borderRadius: Spacing.two,
    paddingVertical: Spacing.two,
    paddingHorizontal: Spacing.three,
  },
  liveText: { color: '#FFFFFF', fontSize: 15, fontWeight: 700 },
  bannerTitle: { color: '#FFFFFF', fontSize: 16, fontWeight: 800 },
  bannerText: { color: '#FFFFFF', fontSize: 14 },
  venue: { fontSize: 26, lineHeight: 32, marginVertical: Spacing.one },
  card: { borderRadius: Spacing.three, padding: Spacing.three, gap: Spacing.three },
  info: { gap: Spacing.half },
  actions: { gap: Spacing.three },
  note: { borderLeftWidth: 4, paddingVertical: Spacing.two, paddingHorizontal: Spacing.three },
  noteText: { fontSize: 15, fontWeight: 500 },
  section: { gap: Spacing.two },
  person: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    paddingVertical: Spacing.two,
    borderBottomWidth: 1,
  },
});

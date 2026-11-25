import { router, useFocusEffect } from 'expo-router';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Platform,
  Pressable,
  RefreshControl,
  SectionList,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import {
  listEvents,
  listVenues,
  type Category,
  type Event,
  type EventGender,
  type Venue,
} from '@/api/events';
import { useSession } from '@/auth/session';
import { EventCard } from '@/components/event-card';
import { describeError } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { FilterRow } from '@/components/ui/filter-row';
import { CATEGORY_OPTIONS, EVENT_GENDER_OPTIONS } from '@/constants/labels';
import { BottomTabInset, MaxContentWidth, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { useLiveReload, useRealtime } from '@/realtime/realtime';
import { dayKey, dayTitle } from '@/utils/dates';

type Section = { key: string; title: string; data: Event[] };

// Calendário: jogos abertos dos próximos 31 dias, agrupados por dia.
export default function GamesScreen() {
  const { user } = useSession();
  const theme = useTheme();

  // Filtros
  const [eligible, setEligible] = useState(true);
  const [search, setSearch] = useState('');
  const [q, setQ] = useState(''); // busca "confirmada" (após uma pausa na digitação)
  const [category, setCategory] = useState<Category | null>(null);
  const [gender, setGender] = useState<EventGender | null>(null);
  const [venueId, setVenueId] = useState<string | null>(null);
  const [showFilters, setShowFilters] = useState(false);

  // Dados
  const [venues, setVenues] = useState<Venue[]>([]);
  const [events, setEvents] = useState<Event[] | null>(null);
  const [truncated, setTruncated] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const request = useRef(0);

  // Espera o usuário parar de digitar (400 ms) antes de buscar.
  useEffect(() => {
    const t = setTimeout(() => setQ(search), 400);
    return () => clearTimeout(t);
  }, [search]);

  const load = useCallback(async () => {
    const mine = ++request.current; // ignora respostas de buscas antigas
    try {
      const res = await listEvents({ eligible, q, category, gender, venueId });
      if (mine !== request.current) return;
      setEvents(res.events);
      setTruncated(res.truncated);
      setError(null);
    } catch (e) {
      if (mine !== request.current) return;
      setError(describeError(e).message);
    }
  }, [eligible, q, category, gender, venueId]);

  // Recarrega ao abrir a aba e quando um filtro muda.
  useFocusEffect(
    useCallback(() => {
      load();
    }, [load]),
  );

  // Tempo real: jogo criado, alterado, cancelado ou com vaga mudando → recarrega.
  useLiveReload('all', load);
  const { connected } = useRealtime();

  // Locais: carregados uma vez (lista fechada, muda raramente).
  useEffect(() => {
    listVenues()
      .then(setVenues)
      .catch(() => {});
  }, []);

  async function refresh() {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  }

  const sections = useMemo<Section[]>(() => {
    const byDay = new Map<string, Section>();
    for (const ev of events ?? []) {
      const d = new Date(ev.starts_at);
      const key = dayKey(d);
      if (!byDay.has(key)) byDay.set(key, { key, title: dayTitle(d), data: [] });
      byDay.get(key)!.data.push(ev);
    }
    return [...byDay.values()];
  }, [events]);

  const activeFilters = [category, gender, venueId].filter(Boolean).length;
  const firstName = user?.name.split(' ')[0];

  const header = (
    <View style={styles.header}>
      <View style={styles.titleRow}>
        <View style={styles.flex}>
          <View style={styles.titleLine}>
            <ThemedText type="subtitle">Jogos</ThemedText>
            {/* Conexão em tempo real: online (verde) ou offline (branco, tentando reconectar). */}
            <View
              style={styles.live}
              accessibilityLabel={
                connected
                  ? 'Atualização em tempo real ativa'
                  : 'Sem atualização em tempo real; tentando reconectar'
              }>
              <View
                style={[
                  styles.liveDot,
                  // Offline: bolinha branca com borda cinza (sem a borda ela some no fundo areia).
                  connected
                    ? { backgroundColor: theme.success, borderColor: theme.success }
                    : { backgroundColor: '#FFFFFF', borderColor: theme.textSecondary },
                ]}
              />
              <ThemedText type="small" themeColor={connected ? 'success' : 'textSecondary'}>
                {connected ? 'online' : 'offline'}
              </ThemedText>
            </View>
          </View>
          <ThemedText themeColor="textSecondary">
            Olá, {firstName}! Encontre um jogo com vaga.
          </ThemedText>
        </View>
        <Pressable
          onPress={() => router.push('/novo-jogo')}
          accessibilityRole="button"
          style={({ pressed }) => [
            styles.create,
            { backgroundColor: theme.accent },
            pressed && styles.pressed,
          ]}>
          <Text style={[styles.createText, { color: theme.onAccent }]}>+ Criar jogo</Text>
        </Pressable>
      </View>

      <TextInput
        accessibilityLabel="Buscar"
        placeholder="Buscar por local, bairro ou descrição"
        placeholderTextColor={theme.textSecondary}
        value={search}
        onChangeText={setSearch}
        autoCorrect={false}
        returnKeyType="search"
        style={[styles.search, { color: theme.text, borderColor: theme.border }]}
      />

      <View style={styles.toolbar}>
        <View style={styles.switchRow}>
          <Switch
            accessibilityLabel="Só jogos que posso jogar"
            value={eligible}
            onValueChange={setEligible}
            trackColor={{ true: theme.primary, false: theme.border }}
            thumbColor="#FFFFFF"
          />
          <ThemedText type="small">Só jogos que posso jogar</ThemedText>
        </View>
        <Pressable
          accessibilityRole="button"
          aria-expanded={showFilters}
          onPress={() => setShowFilters((s) => !s)}
          hitSlop={8}>
          <ThemedText type="linkPrimary">
            {showFilters
              ? 'Ocultar filtros'
              : activeFilters
                ? `Filtros (${activeFilters})`
                : 'Filtros'}
          </ThemedText>
        </Pressable>
      </View>

      {showFilters && (
        <View style={styles.filters}>
          <FilterRow
            label="Local"
            options={venues.map((v) => ({ value: v.id, label: v.name }))}
            value={venueId}
            onChange={setVenueId}
          />
          <FilterRow
            label="Categoria"
            options={CATEGORY_OPTIONS}
            value={category}
            onChange={setCategory}
            allLabel="Todas"
          />
          <FilterRow
            label="Gênero"
            options={EVENT_GENDER_OPTIONS}
            value={gender}
            onChange={setGender}
          />
        </View>
      )}

      {truncated && (
        <ThemedText type="small" themeColor="warning">
          Há muitos jogos; mostrando só os primeiros. Use os filtros para refinar.
        </ThemedText>
      )}
    </View>
  );

  return (
    <SafeAreaView
      style={[styles.flex, { backgroundColor: theme.background }]}
      edges={['top', 'left', 'right']}>
      <SectionList
        sections={sections}
        keyExtractor={(ev) => ev.id}
        renderItem={({ item }) => <EventCard event={item} />}
        renderSectionHeader={({ section }) => (
          <ThemedText
            type="smallBold"
            style={[styles.dayTitle, { backgroundColor: theme.background }]}>
            {section.title}
          </ThemedText>
        )}
        ItemSeparatorComponent={Separator}
        ListHeaderComponent={header}
        ListEmptyComponent={
          <Empty
            loading={events === null && !error}
            error={error}
            onRetry={load}
            eligible={eligible}
            filtered={!!q || activeFilters > 0}
          />
        }
        refreshControl={
          <RefreshControl refreshing={refreshing} onRefresh={refresh} colors={[theme.primary]} />
        }
        stickySectionHeadersEnabled
        keyboardShouldPersistTaps="handled"
        style={styles.flex}
        contentContainerStyle={styles.list}
      />
    </SafeAreaView>
  );
}

function Separator() {
  return <View style={styles.separator} />;
}

function Empty({
  loading,
  error,
  onRetry,
  eligible,
  filtered,
}: {
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  eligible: boolean;
  filtered: boolean;
}) {
  const theme = useTheme();
  if (loading) return <ActivityIndicator color={theme.primary} style={styles.empty} />;
  if (error) {
    return (
      <View style={styles.empty}>
        <ThemedText themeColor="danger" style={styles.center}>
          {error}
        </ThemedText>
        <Button title="Tentar de novo" variant="outline" onPress={onRetry} />
      </View>
    );
  }
  return (
    <View style={styles.empty}>
      <ThemedText type="smallBold" style={styles.center}>
        Nenhum jogo encontrado
      </ThemedText>
      <ThemedText type="small" themeColor="textSecondary" style={styles.center}>
        {filtered
          ? 'Tente mudar a busca ou os filtros.'
          : eligible
            ? 'Nenhum jogo para a sua categoria e gênero. Desligue "Só jogos que posso jogar" para ver todos.'
            : 'Ainda não há jogos marcados para os próximos 31 dias.'}
      </ThemedText>
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  list: {
    width: '100%',
    maxWidth: MaxContentWidth,
    alignSelf: 'center',
    paddingHorizontal: Spacing.four,
    // No navegador a barra de abas fica no topo, por cima do conteúdo.
    paddingTop: Platform.OS === 'web' ? Spacing.six + Spacing.four : Spacing.four,
    paddingBottom: BottomTabInset + Spacing.four,
  },
  header: { gap: Spacing.three, marginBottom: Spacing.two },
  titleLine: { flexDirection: 'row', alignItems: 'center', gap: Spacing.two },
  live: { flexDirection: 'row', alignItems: 'center', gap: Spacing.one },
  liveDot: { width: 10, height: 10, borderRadius: 5, borderWidth: 1.5 },
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: Spacing.three },
  create: {
    minHeight: 44,
    paddingHorizontal: Spacing.three,
    borderRadius: Spacing.three,
    alignItems: 'center',
    justifyContent: 'center',
  },
  createText: { fontSize: 15, fontWeight: 800 },
  pressed: { opacity: 0.8 },
  search: {
    minHeight: 44,
    borderWidth: 1.5,
    borderRadius: Spacing.two,
    paddingHorizontal: Spacing.three,
    fontSize: 16,
    backgroundColor: '#FFFFFF',
  },
  toolbar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: Spacing.two,
  },
  switchRow: { flexDirection: 'row', alignItems: 'center', gap: Spacing.two, flexShrink: 1 },
  filters: { gap: Spacing.three },
  dayTitle: { paddingTop: Spacing.three, paddingBottom: Spacing.two },
  separator: { height: Spacing.two },
  empty: { paddingVertical: Spacing.five, gap: Spacing.three, alignItems: 'center' },
  center: { textAlign: 'center' },
});

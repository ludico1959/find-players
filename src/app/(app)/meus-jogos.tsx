import { router, useFocusEffect } from 'expo-router';
import { useCallback, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  Platform,
  RefreshControl,
  SectionList,
  StyleSheet,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { myEvents, type MyEvents } from '@/api/account';
import type { Event } from '@/api/events';
import { EventCard } from '@/components/event-card';
import { describeError } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { BottomTabInset, MaxContentWidth, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { useLiveReload } from '@/realtime/realtime';

type Section = { key: string; title: string; data: Event[] };

// Meus jogos: os que organizo, os que vou jogar e os em que estou na lista de espera
// (próximos 31 dias, incluindo cancelados).
export default function MyEventsScreen() {
  const theme = useTheme();
  const [data, setData] = useState<MyEvents | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  const load = useCallback(async () => {
    try {
      setData(await myEvents());
      setError(null);
    } catch (e) {
      setError(describeError(e).message);
    }
  }, []);

  useFocusEffect(
    useCallback(() => {
      load();
    }, [load]),
  );
  // Tempo real: qualquer mudança em jogos recarrega a lista.
  useLiveReload('all', load);

  async function refresh() {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  }

  const sections = useMemo<Section[]>(() => {
    if (!data) return [];
    const mine = new Set(data.created.map((e) => e.id));
    // Jogos que vão acontecer primeiro (por data); cancelados no fim.
    const order = (list: Event[]) =>
      [...list].sort((a, b) => Number(a.status === 'cancelled') - Number(b.status === 'cancelled'));
    return [
      { key: 'created', title: 'Organizo', data: order(data.created) },
      // Os jogos que organizo e também jogo já aparecem em "Organizo".
      {
        key: 'joined',
        title: 'Vou jogar',
        data: order(data.joined.filter((e) => !mine.has(e.id))),
      },
      { key: 'waitlisted', title: 'Na lista de espera', data: order(data.waitlisted) },
    ].filter((s) => s.data.length > 0);
  }, [data]);

  return (
    <SafeAreaView
      style={[styles.flex, { backgroundColor: theme.background }]}
      edges={['top', 'left', 'right']}>
      <SectionList
        sections={sections}
        keyExtractor={(ev, i) => `${ev.id}-${i}`}
        renderItem={({ item }) => <EventCard event={item} showDate />}
        renderSectionHeader={({ section }) => (
          <ThemedText
            type="smallBold"
            style={[styles.sectionTitle, { backgroundColor: theme.background }]}>
            {section.title} ({section.data.length})
          </ThemedText>
        )}
        ItemSeparatorComponent={Separator}
        ListHeaderComponent={
          <View style={styles.header}>
            <ThemedText type="subtitle">Meus jogos</ThemedText>
            <ThemedText themeColor="textSecondary">Seus jogos dos próximos 31 dias.</ThemedText>
          </View>
        }
        ListEmptyComponent={
          !data && !error ? (
            <ActivityIndicator color={theme.primary} style={styles.empty} />
          ) : error ? (
            <View style={styles.empty}>
              <ThemedText themeColor="danger" style={styles.center}>
                {error}
              </ThemedText>
              <Button title="Tentar de novo" variant="outline" onPress={load} />
            </View>
          ) : (
            <View style={styles.empty}>
              <ThemedText type="smallBold" style={styles.center}>
                Você ainda não tem jogos marcados
              </ThemedText>
              <ThemedText type="small" themeColor="textSecondary" style={styles.center}>
                Entre num jogo com vaga ou crie o seu.
              </ThemedText>
              <Button title="Ver jogos" onPress={() => router.navigate('/')} />
            </View>
          )
        }
        refreshControl={
          <RefreshControl refreshing={refreshing} onRefresh={refresh} colors={[theme.primary]} />
        }
        stickySectionHeadersEnabled
        style={styles.flex}
        contentContainerStyle={styles.list}
      />
    </SafeAreaView>
  );
}

function Separator() {
  return <View style={styles.separator} />;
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
  header: { gap: Spacing.one, marginBottom: Spacing.two },
  sectionTitle: { paddingTop: Spacing.three, paddingBottom: Spacing.two },
  separator: { height: Spacing.two },
  empty: { paddingVertical: Spacing.five, gap: Spacing.three, alignItems: 'center' },
  center: { textAlign: 'center' },
});

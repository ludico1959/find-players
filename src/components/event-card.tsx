import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import type { Event } from '@/api/events';
import { ThemedText } from '@/components/themed-text';
import { genderLabel } from '@/constants/labels';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { formatTime, shortDayLabel } from '@/utils/dates';

// Cartão de um jogo no calendário: horário, local, categoria, gênero e vagas. Toque abre os detalhes.
// `showDate`: mostra o dia acima do horário (listas que não são agrupadas por dia).
export function EventCard({ event, showDate }: { event: Event; showDate?: boolean }) {
  const theme = useTheme();
  const start = new Date(event.starts_at);
  const full = event.spots_left === 0;
  const cancelled = event.status === 'cancelled';
  const status = cancelled ? 'cancelado' : full ? 'lotado' : `${event.spots_left} vagas`;

  return (
    // Pressable + router.push (e não <Link asChild>): no navegador o Link descarta estilos
    // em forma de função, e o cartão perdia o fundo e o layout.
    <Pressable
      onPress={() => router.push({ pathname: '/evento/[id]', params: { id: event.id } })}
      accessibilityRole="link"
      accessibilityLabel={`${showDate ? shortDayLabel(start) + ', ' : ''}${formatTime(start)}, ${event.venue.name}, ${status}`}
      style={({ pressed }) => [
        styles.card,
        { backgroundColor: theme.backgroundElement },
        pressed && styles.pressed,
        cancelled && styles.cancelled,
      ]}>
      <View style={{ width: showDate ? 76 : 52 }}>
        {showDate && (
          <ThemedText type="small" themeColor="textSecondary">
            {shortDayLabel(start)}
          </ThemedText>
        )}
        <Text style={[styles.time, { color: theme.primary }]}>{formatTime(start)}</Text>
      </View>

      <View style={styles.body}>
        <ThemedText type="smallBold" numberOfLines={1}>
          {event.venue.name}
        </ThemedText>
        <ThemedText type="small" themeColor="textSecondary" numberOfLines={1}>
          {event.venue.neighborhood} · {event.venue.city}
        </ThemedText>

        <View style={styles.tags}>
          <Tag label={`Cat. ${event.category}`} />
          <Tag label={genderLabel(event.gender)} />
          {!cancelled && event.is_registered && (
            <Tag label="Inscrito" color={theme.success} filled />
          )}
          {!cancelled && event.is_waitlisted && (
            <Tag label="Na espera" color={theme.warning} filled />
          )}
        </View>
      </View>

      <View style={styles.spots}>
        {cancelled ? (
          <Text style={[styles.cancelledText, { color: theme.danger }]}>Cancelado</Text>
        ) : full ? (
          <>
            <Text style={[styles.spotsNumber, { color: theme.danger }]}>Lotado</Text>
            {event.waitlist_count > 0 && (
              <ThemedText type="small" themeColor="textSecondary">
                {event.waitlist_count} na espera
              </ThemedText>
            )}
          </>
        ) : (
          <>
            {/* Destaque laranja com texto escuro (contraste). */}
            <View style={[styles.spotsBadge, { backgroundColor: theme.accent }]}>
              <Text style={[styles.spotsNumber, { color: theme.onAccent }]}>
                {event.spots_left}
              </Text>
            </View>
            <ThemedText type="small" themeColor="textSecondary">
              {event.spots_left === 1 ? 'vaga' : 'vagas'}
            </ThemedText>
          </>
        )}
      </View>
    </Pressable>
  );
}

function Tag({ label, color, filled }: { label: string; color?: string; filled?: boolean }) {
  const theme = useTheme();
  const c = color ?? theme.textSecondary;
  return (
    <View style={[styles.tag, { borderColor: c, backgroundColor: filled ? c : 'transparent' }]}>
      <Text style={[styles.tagText, { color: filled ? '#FFFFFF' : c }]}>{label}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    flexDirection: 'row',
    alignItems: 'center',
    borderRadius: Spacing.three,
    padding: Spacing.three,
    gap: Spacing.three,
  },
  pressed: { opacity: 0.85 },
  cancelledText: { fontSize: 13, fontWeight: 800 },
  time: { fontSize: 18, fontWeight: 800 },
  body: { flex: 1, gap: Spacing.half },
  tags: { flexDirection: 'row', flexWrap: 'wrap', gap: Spacing.one, marginTop: Spacing.one },
  tag: {
    borderWidth: 1,
    borderRadius: Spacing.two,
    paddingHorizontal: Spacing.two,
    paddingVertical: 1,
  },
  tagText: { fontSize: 12, fontWeight: 700 },
  spots: { alignItems: 'center', minWidth: 56 },
  spotsBadge: {
    minWidth: 36,
    height: 36,
    borderRadius: 18,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: Spacing.two,
  },
  spotsNumber: { fontSize: 16, fontWeight: 800 },
});

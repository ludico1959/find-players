import { Link } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import type { Event } from '@/api/events';
import { ThemedText } from '@/components/themed-text';
import { genderLabel } from '@/constants/labels';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { formatTime } from '@/utils/dates';

// Cartão de um jogo no calendário: horário, local, categoria, gênero e vagas. Toque abre os detalhes.
export function EventCard({ event }: { event: Event }) {
  const theme = useTheme();
  const start = new Date(event.starts_at);
  const full = event.spots_left === 0;

  return (
    <Link href={{ pathname: '/evento/[id]', params: { id: event.id } }} asChild>
      <Pressable
        accessibilityRole="link"
        accessibilityLabel={`${formatTime(start)}, ${event.venue.name}, ${full ? 'lotado' : `${event.spots_left} vagas`}`}
        style={({ pressed }) => [
          styles.card,
          { backgroundColor: theme.backgroundElement },
          pressed && styles.pressed,
        ]}>
        <View style={styles.timeCol}>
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
            {event.is_registered && <Tag label="Inscrito" color={theme.success} filled />}
            {event.is_waitlisted && <Tag label="Na espera" color={theme.warning} filled />}
          </View>
        </View>

        <View style={styles.spots}>
          {full ? (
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
    </Link>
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
  timeCol: { width: 52 },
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

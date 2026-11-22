import { useEffect, useMemo, useState } from 'react';
import { Pressable, StyleSheet, Switch, View } from 'react-native';

import {
  listVenues,
  type Category,
  type EventGender,
  type EventInput,
  type Venue,
} from '@/api/events';
import { describeError, FormError } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { ChipRow } from '@/components/ui/chip-row';
import { ChoiceChips } from '@/components/ui/choice-chips';
import { Stepper } from '@/components/ui/stepper';
import { TextField } from '@/components/ui/text-field';
import { CATEGORY_OPTIONS, EVENT_GENDER_OPTIONS } from '@/constants/labels';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { combine, dayKey, hhmm, nextDays, shortDayLabel, TIME_SLOTS } from '@/utils/dates';
import { allowedCategories } from '@/utils/eligibility';

export type EventFormValues = {
  startsAt: Date;
  category: Category;
  gender: EventGender;
  maxPlayers: number;
  venueId: string;
  description: string | null;
};

type Props = {
  /** Valores iniciais (edição). Sem eles, o formulário começa com sugestões. */
  initial?: EventFormValues;
  /** Categoria do usuário, sugerida ao criar. */
  defaultCategory: Category;
  submitLabel: string;
  /** Só na criação: mostra "Vou jogar também". */
  askJoin?: boolean;
  onSubmit: (input: EventInput, join: boolean) => Promise<void>;
};

const DAYS_AHEAD = 30;

// Formulário de jogo, usado para criar e para editar.
export function EventForm({ initial, defaultCategory, submitLabel, askJoin, onSubmit }: Props) {
  const theme = useTheme();
  const [venues, setVenues] = useState<Venue[] | null>(null);

  const [day, setDay] = useState(() => dayKey(initial?.startsAt ?? nextDays(2)[1]));
  const [time, setTime] = useState(() => (initial ? hhmm(initial.startsAt) : '19:00'));
  const [venueId, setVenueId] = useState<string | null>(initial?.venueId ?? null);
  const [category, setCategory] = useState<Category>(initial?.category ?? defaultCategory);
  const [gender, setGender] = useState<EventGender>(initial?.gender ?? 'livre');
  const [maxPlayers, setMaxPlayers] = useState(initial?.maxPlayers ?? 4);
  const [description, setDescription] = useState(initial?.description ?? '');
  const [join, setJoin] = useState(true);

  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    listVenues()
      .then(setVenues)
      .catch((e) => setError(describeError(e).message));
  }, []);

  // Dias e horários oferecidos; na edição, inclui o valor atual mesmo se estiver fora da lista.
  const dayOptions = useMemo(() => {
    const days = nextDays(DAYS_AHEAD).map((d) => ({ value: dayKey(d), label: shortDayLabel(d) }));
    if (initial && !days.some((d) => d.value === dayKey(initial.startsAt))) {
      days.unshift({ value: dayKey(initial.startsAt), label: shortDayLabel(initial.startsAt) });
    }
    return days;
  }, [initial]);
  const timeOptions = useMemo(() => {
    const times =
      initial && !TIME_SLOTS.includes(hhmm(initial.startsAt))
        ? [...TIME_SLOTS, hhmm(initial.startsAt)].sort()
        : TIME_SLOTS;
    return times.map((t) => ({ value: t, label: t }));
  }, [initial]);

  // Ao editar um campo, some o erro dele.
  function edit<T>(keys: string[], set: (v: T) => void) {
    return (v: T) => {
      set(v);
      setFields((f) => Object.fromEntries(Object.entries(f).filter(([k]) => !keys.includes(k))));
    };
  }

  function changeGender(g: EventGender) {
    edit(['gender', 'max_players'], setGender)(g);
    // No misto as vagas são duplas (1 homem + 1 mulher): número par, mínimo 4.
    if (g === 'misto') setMaxPlayers((n) => Math.max(4, n + (n % 2)));
  }

  async function submit() {
    const f: Record<string, string> = {};
    const startsAt = combine(day, time);
    if (startsAt <= new Date()) f.starts_at = 'escolha um horário no futuro';
    if (!venueId) f.venue_id = 'escolha o local';
    setFields(f);
    if (Object.keys(f).length > 0) {
      setError('Confira os campos destacados.');
      return;
    }

    setError(null);
    setLoading(true);
    try {
      await onSubmit(
        {
          starts_at: startsAt.toISOString(),
          category,
          gender,
          max_players: maxPlayers,
          venue_id: venueId!,
          description: description.trim() || null,
        },
        join,
      );
    } catch (e) {
      const d = describeError(e);
      setError(d.message);
      setFields(d.fields);
      setLoading(false);
    }
  }

  const misto = gender === 'misto';

  return (
    <View style={styles.form}>
      <FormError message={error} />

      <ChipRow
        label="Dia"
        options={dayOptions}
        value={day}
        onChange={edit(['starts_at'], setDay)}
        error={fields.starts_at}
      />
      <ChipRow
        label="Horário"
        options={timeOptions}
        value={time}
        onChange={edit(['starts_at'], setTime)}
      />

      <View style={styles.group}>
        <ThemedText type="smallBold">Local</ThemedText>
        <View accessibilityRole="radiogroup" accessibilityLabel="Local" style={styles.venues}>
          {venues === null && (
            <ThemedText type="small" themeColor="textSecondary">
              Carregando locais…
            </ThemedText>
          )}
          {venues?.map((v) => {
            const selected = v.id === venueId;
            return (
              <Pressable
                key={v.id}
                accessibilityRole="radio"
                aria-checked={selected}
                accessibilityLabel={v.name}
                onPress={() => edit(['venue_id'], setVenueId)(v.id)}
                style={({ pressed }) => [
                  styles.venue,
                  {
                    borderColor: selected
                      ? theme.primary
                      : fields.venue_id
                        ? theme.danger
                        : theme.border,
                    backgroundColor: selected ? theme.backgroundSelected : '#FFFFFF',
                  },
                  pressed && styles.pressed,
                ]}>
                <View style={[styles.radio, { borderColor: theme.primary }]}>
                  {selected && (
                    <View style={[styles.radioDot, { backgroundColor: theme.primary }]} />
                  )}
                </View>
                <View style={styles.flex}>
                  <ThemedText type="smallBold">{v.name}</ThemedText>
                  <ThemedText type="small" themeColor="textSecondary">
                    {v.address} · {v.neighborhood}
                  </ThemedText>
                </View>
              </Pressable>
            );
          })}
        </View>
        {fields.venue_id && (
          <ThemedText type="small" themeColor="danger">
            {fields.venue_id}
          </ThemedText>
        )}
      </View>

      <ChoiceChips
        label="Categoria do jogo"
        options={CATEGORY_OPTIONS}
        value={category}
        onChange={edit(['category'], setCategory)}
        hint={`Aceita jogadores das categorias ${allowedCategories(category).join(', ')}.`}
        error={fields.category}
      />
      <ChoiceChips
        label="Gênero"
        options={EVENT_GENDER_OPTIONS}
        value={gender}
        onChange={changeGender}
        hint={
          misto
            ? 'Misto: duplas de 1 homem + 1 mulher; metade das vagas para cada gênero.'
            : gender === 'livre'
              ? 'Livre: qualquer gênero, sem divisão de vagas.'
              : undefined
        }
        error={fields.gender}
      />
      <Stepper
        label="Número de jogadores"
        value={maxPlayers}
        onChange={edit(['max_players'], setMaxPlayers)}
        min={misto ? 4 : 2}
        max={64}
        step={misto ? 2 : 1}
        hint={misto ? 'No misto o número é par (mínimo 4).' : undefined}
        error={fields.max_players}
      />
      <TextField
        label="Descrição (opcional)"
        value={description}
        onChangeText={edit(['description'], setDescription)}
        placeholder="Ex.: trazer bolas, nível do jogo, divisão da quadra"
        multiline
        maxLength={1000}
        style={styles.description}
        error={fields.description}
      />

      {askJoin && (
        <View style={styles.switchRow}>
          <Switch
            accessibilityLabel="Vou jogar também"
            value={join}
            onValueChange={setJoin}
            trackColor={{ true: theme.primary, false: theme.border }}
            thumbColor="#FFFFFF"
          />
          <ThemedText type="small">Vou jogar também (já ocupo uma vaga)</ThemedText>
        </View>
      )}

      <Button title={submitLabel} variant="accent" onPress={submit} loading={loading} />
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  form: { gap: Spacing.four },
  group: { gap: Spacing.one },
  venues: { gap: Spacing.two },
  venue: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderWidth: 1.5,
    borderRadius: Spacing.three,
    padding: Spacing.three,
  },
  radio: {
    width: 20,
    height: 20,
    borderRadius: 10,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
  },
  radioDot: { width: 10, height: 10, borderRadius: 5 },
  pressed: { opacity: 0.85 },
  description: { minHeight: 88, paddingTop: Spacing.two, textAlignVertical: 'top' },
  switchRow: { flexDirection: 'row', alignItems: 'center', gap: Spacing.two },
});

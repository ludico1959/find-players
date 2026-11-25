import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

export type ChipOption<T> = { value: T; label: string };

type Props<T> = {
  label: string;
  options: readonly ChipOption<T>[];
  value: T;
  onChange: (value: T) => void;
  error?: string;
  hint?: string;
  /** Como comparar valores (padrão: String(valor)). */
  keyOf?: (value: T) => string;
};

// Linha de botões com rolagem horizontal para escolher uma opção (datas, horários, filtros).
export function ChipRow<T>({ label, options, value, onChange, error, hint, keyOf }: Props<T>) {
  const theme = useTheme();
  const key = keyOf ?? ((v: T) => String(v));

  return (
    <View style={styles.container}>
      <ThemedText type="smallBold">{label}</ThemedText>
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        contentContainerStyle={styles.row}
        accessibilityRole="radiogroup"
        accessibilityLabel={label}>
        {options.map((opt) => {
          const selected = key(opt.value) === key(value);
          return (
            <Pressable
              key={key(opt.value)}
              accessibilityRole="radio"
              aria-checked={selected}
              onPress={() => onChange(opt.value)}
              style={({ pressed }) => [
                styles.chip,
                {
                  backgroundColor: selected ? theme.primary : '#FFFFFF',
                  borderColor: selected ? theme.primary : error ? theme.danger : theme.border,
                },
                pressed && styles.pressed,
              ]}>
              <Text style={[styles.text, { color: selected ? theme.onPrimary : theme.text }]}>
                {opt.label}
              </Text>
            </Pressable>
          );
        })}
      </ScrollView>
      {error ? (
        <ThemedText type="small" themeColor="danger">
          {error}
        </ThemedText>
      ) : hint ? (
        <ThemedText type="small" themeColor="textSecondary">
          {hint}
        </ThemedText>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: Spacing.one },
  row: { gap: Spacing.two, paddingRight: Spacing.three },
  chip: {
    minHeight: 40,
    paddingHorizontal: Spacing.three,
    borderRadius: Spacing.five,
    borderWidth: 1.5,
    alignItems: 'center',
    justifyContent: 'center',
  },
  text: { fontSize: 14, fontWeight: 600 },
  pressed: { opacity: 0.8 },
});

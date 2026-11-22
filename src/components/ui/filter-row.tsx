import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type Option<T extends string> = { value: T; label: string };

type Props<T extends string> = {
  label: string;
  options: readonly Option<T>[];
  /** null = "Todos" (sem filtro). */
  value: T | null;
  onChange: (value: T | null) => void;
  allLabel?: string;
};

// Linha de filtro com rolagem horizontal: "Todos" + uma opção por valor.
export function FilterRow<T extends string>({
  label,
  options,
  value,
  onChange,
  allLabel = 'Todos',
}: Props<T>) {
  const theme = useTheme();
  const all: { value: T | null; label: string }[] = [{ value: null, label: allLabel }, ...options];

  return (
    <View style={styles.container}>
      <ThemedText type="smallBold" themeColor="textSecondary">
        {label}
      </ThemedText>
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        contentContainerStyle={styles.row}
        accessibilityRole="radiogroup"
        accessibilityLabel={label}>
        {all.map((opt) => {
          const selected = opt.value === value;
          return (
            <Pressable
              key={opt.value ?? '__all'}
              accessibilityRole="radio"
              accessibilityState={{ checked: selected }}
              onPress={() => onChange(opt.value)}
              style={({ pressed }) => [
                styles.chip,
                {
                  backgroundColor: selected ? theme.primary : '#FFFFFF',
                  borderColor: selected ? theme.primary : theme.border,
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
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: Spacing.one },
  row: { gap: Spacing.two, paddingRight: Spacing.three },
  chip: {
    minHeight: 36,
    paddingHorizontal: Spacing.three,
    borderRadius: Spacing.five,
    borderWidth: 1.5,
    alignItems: 'center',
    justifyContent: 'center',
  },
  text: { fontSize: 14, fontWeight: 600 },
  pressed: { opacity: 0.8 },
});

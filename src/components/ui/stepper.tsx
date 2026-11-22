import { Pressable, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type Props = {
  label: string;
  value: number;
  onChange: (value: number) => void;
  min: number;
  max: number;
  step?: number;
  error?: string;
  hint?: string;
};

// Campo numérico com botões − e + (ex.: número de vagas).
export function Stepper({ label, value, onChange, min, max, step = 1, error, hint }: Props) {
  const theme = useTheme();

  const button = (sign: '−' | '+', next: number, disabled: boolean) => (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={sign === '+' ? `Aumentar ${label}` : `Diminuir ${label}`}
      aria-disabled={disabled}
      disabled={disabled}
      onPress={() => onChange(next)}
      style={({ pressed }) => [
        styles.button,
        { borderColor: theme.primary },
        pressed && styles.pressed,
        disabled && styles.disabled,
      ]}>
      <Text style={[styles.sign, { color: theme.primary }]}>{sign}</Text>
    </Pressable>
  );

  return (
    <View style={styles.container}>
      <ThemedText type="smallBold">{label}</ThemedText>
      <View style={styles.row}>
        {button('−', Math.max(min, value - step), value - step < min)}
        <Text
          accessibilityLabel={`${label}: ${value}`}
          style={[styles.value, { color: theme.text }]}>
          {value}
        </Text>
        {button('+', Math.min(max, value + step), value + step > max)}
      </View>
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
  row: { flexDirection: 'row', alignItems: 'center', gap: Spacing.three },
  button: {
    width: 44,
    height: 44,
    borderRadius: 22,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
  },
  sign: { fontSize: 22, fontWeight: 700, lineHeight: 24 },
  value: { fontSize: 22, fontWeight: 800, minWidth: 36, textAlign: 'center' },
  pressed: { opacity: 0.7 },
  disabled: { opacity: 0.35 },
});

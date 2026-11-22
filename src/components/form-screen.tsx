import type { PropsWithChildren } from 'react';
import { KeyboardAvoidingView, Platform, ScrollView, StyleSheet, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { ApiError } from '@/api/client';
import { ThemedText } from '@/components/themed-text';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

// Moldura das telas de formulário: rolagem, teclado não cobre os campos, largura limitada no navegador.
export function FormScreen({ children }: PropsWithChildren) {
  const theme = useTheme();
  return (
    <SafeAreaView style={[styles.flex, { backgroundColor: theme.background }]}>
      <KeyboardAvoidingView
        style={styles.flex}
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <ScrollView contentContainerStyle={styles.scroll} keyboardShouldPersistTaps="handled">
          <View style={styles.content}>{children}</View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

// Caixa de erro geral do formulário (ex.: "email ou senha inválidos").
export function FormError({ message }: { message: string | null }) {
  const theme = useTheme();
  if (!message) return null;
  return (
    <View
      accessibilityRole="alert"
      style={[styles.error, { borderColor: theme.danger, backgroundColor: '#FDECEA' }]}>
      <ThemedText type="small" themeColor="danger">
        {message}
      </ThemedText>
    </View>
  );
}

// Converte um erro de chamada à API em mensagem geral + erros por campo.
export function describeError(e: unknown): { message: string; fields: Record<string, string> } {
  if (e instanceof ApiError) {
    if (e.code === 'validation_error') {
      return { message: 'Confira os campos destacados.', fields: e.fields ?? {} };
    }
    return { message: e.message, fields: e.fields ?? {} };
  }
  return { message: 'Algo deu errado. Tente de novo.', fields: {} };
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  scroll: { flexGrow: 1, justifyContent: 'center', padding: Spacing.four },
  content: { width: '100%', maxWidth: 440, alignSelf: 'center', gap: Spacing.three },
  error: { borderWidth: 1, borderRadius: Spacing.two, padding: Spacing.three },
});

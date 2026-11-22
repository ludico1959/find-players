import { Link } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { useSession } from '@/auth/session';
import { describeError, FormError, FormScreen } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { Spacing } from '@/constants/theme';

export default function LoginScreen() {
  const { signIn } = useSession();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function submit() {
    if (!email.trim() || !password) {
      setError('Preencha email e senha.');
      return;
    }
    setError(null);
    setLoading(true);
    try {
      // Ao logar, o layout raiz troca para as telas do app automaticamente.
      await signIn(email.trim(), password);
    } catch (e) {
      setError(describeError(e).message);
      setLoading(false);
    }
  }

  return (
    <FormScreen>
      <View style={styles.header}>
        <ThemedText type="subtitle" themeColor="primary">
          Find Players
        </ThemedText>
        <ThemedText themeColor="textSecondary">
          Encontre parceiros e complete seu jogo de beach tennis.
        </ThemedText>
      </View>

      <FormError message={error} />

      <TextField
        label="Email"
        value={email}
        onChangeText={setEmail}
        autoCapitalize="none"
        autoComplete="email"
        keyboardType="email-address"
        textContentType="emailAddress"
        placeholder="voce@exemplo.com"
      />
      <TextField
        label="Senha"
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        autoComplete="current-password"
        textContentType="password"
        onSubmitEditing={submit}
      />

      <Button title="Entrar" onPress={submit} loading={loading} />

      <View style={styles.forgot}>
        <Link
          href={{
            pathname: '/recuperar-senha',
            params: email.trim() ? { email: email.trim() } : {},
          }}
          replace>
          <ThemedText type="linkPrimary">Esqueci minha senha</ThemedText>
        </Link>
      </View>

      <View style={styles.footer}>
        <ThemedText type="small" themeColor="textSecondary">
          Ainda não tem conta?
        </ThemedText>
        <Link href="/register" replace>
          <ThemedText type="linkPrimary">Criar conta</ThemedText>
        </Link>
      </View>
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  header: { gap: Spacing.two, marginBottom: Spacing.three },
  forgot: { alignItems: 'center' },
  footer: {
    flexDirection: 'row',
    justifyContent: 'center',
    alignItems: 'center',
    gap: Spacing.two,
  },
});

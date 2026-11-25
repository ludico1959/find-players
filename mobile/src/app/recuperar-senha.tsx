import { Link, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { forgotPassword } from '@/api/account';
import { ApiError } from '@/api/client';
import { useSession } from '@/auth/session';
import { describeError, FormError, FormScreen } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { TextField } from '@/components/ui/text-field';
import { Spacing } from '@/constants/theme';

const RESEND_AFTER_S = 60; // a API ignora novos pedidos em menos de 1 minuto

// Recuperar senha em dois passos: (1) email → código enviado; (2) código + nova senha → entra no app.
export default function RecoverPasswordScreen() {
  const params = useLocalSearchParams<{ email?: string }>();
  const { resetPassword } = useSession();
  const [step, setStep] = useState<'email' | 'code'>('email');
  const [email, setEmail] = useState(params.email ?? '');
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [repeat, setRepeat] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [wait, setWait] = useState(0); // segundos até poder reenviar

  useEffect(() => {
    if (wait <= 0) return;
    const t = setTimeout(() => setWait((w) => w - 1), 1000);
    return () => clearTimeout(t);
  }, [wait]);

  async function sendCode() {
    if (!/^\S+@\S+\.\S+$/.test(email.trim())) {
      setFields({ email: 'email inválido' });
      return;
    }
    setFields({});
    setError(null);
    setLoading(true);
    try {
      await forgotPassword(email.trim());
      setStep('code');
      setWait(RESEND_AFTER_S);
      setNotice(
        `Se ${email.trim()} tiver conta, enviamos um código de 6 dígitos. Ele vale por 15 minutos.`,
      );
    } catch (e) {
      setError(describeError(e).message);
    }
    setLoading(false);
  }

  async function reset() {
    const f: Record<string, string> = {};
    if (!/^\d{6}$/.test(code)) f.code = 'o código tem 6 números';
    if (password.length < 8) f.new_password = 'mínimo de 8 caracteres';
    else if (password !== repeat) f.repeat = 'as senhas não conferem';
    setFields(f);
    if (Object.keys(f).length > 0) return;

    setError(null);
    setLoading(true);
    try {
      // Deu certo: a sessão começa e o app troca para as telas de quem está logado.
      await resetPassword(email.trim(), code, password);
    } catch (e) {
      const d = describeError(e);
      setError(
        e instanceof ApiError && e.code === 'invalid_reset_code'
          ? 'Código errado ou vencido. Confira o código ou peça outro (após 5 tentativas erradas ele é descartado).'
          : d.message,
      );
      setFields(d.fields);
      setLoading(false);
    }
  }

  return (
    <FormScreen>
      <View style={styles.header}>
        <ThemedText type="subtitle" themeColor="primary">
          Recuperar senha
        </ThemedText>
        <ThemedText themeColor="textSecondary">
          {step === 'email'
            ? 'Informe seu email. Vamos enviar um código para você criar uma senha nova.'
            : 'Digite o código que chegou no seu email e escolha a nova senha.'}
        </ThemedText>
      </View>

      {notice && (
        <ThemedText type="small" themeColor="success" accessibilityRole="alert">
          {notice}
        </ThemedText>
      )}
      <FormError message={error} />

      {step === 'email' ? (
        <>
          <TextField
            label="Email"
            value={email}
            onChangeText={setEmail}
            autoCapitalize="none"
            autoComplete="email"
            keyboardType="email-address"
            textContentType="emailAddress"
            onSubmitEditing={sendCode}
            error={fields.email}
          />
          <Button title="Enviar código" onPress={sendCode} loading={loading} />
        </>
      ) : (
        <>
          <TextField
            label="Código"
            value={code}
            onChangeText={(v) => setCode(v.replace(/\D/g, '').slice(0, 6))}
            keyboardType="number-pad"
            autoComplete="one-time-code"
            textContentType="oneTimeCode"
            placeholder="000000"
            maxLength={6}
            error={fields.code}
          />
          <TextField
            label="Nova senha"
            value={password}
            onChangeText={setPassword}
            secureTextEntry
            autoComplete="new-password"
            textContentType="newPassword"
            hint="Mínimo de 8 caracteres"
            error={fields.new_password}
          />
          <TextField
            label="Repita a nova senha"
            value={repeat}
            onChangeText={setRepeat}
            secureTextEntry
            autoComplete="new-password"
            error={fields.repeat}
          />
          <Button title="Salvar nova senha" onPress={reset} loading={loading} />

          <View style={styles.links}>
            <Pressable
              accessibilityRole="button"
              aria-disabled={wait > 0 || loading}
              disabled={wait > 0 || loading}
              onPress={sendCode}
              hitSlop={8}>
              <ThemedText type="linkPrimary" themeColor={wait > 0 ? 'textSecondary' : 'primary'}>
                {wait > 0 ? `Reenviar código em ${wait}s` : 'Reenviar código'}
              </ThemedText>
            </Pressable>
            <Pressable
              accessibilityRole="button"
              onPress={() => {
                setStep('email');
                setNotice(null);
                setError(null);
              }}
              hitSlop={8}>
              <ThemedText type="linkPrimary">Trocar email</ThemedText>
            </Pressable>
          </View>
        </>
      )}

      <View style={styles.footer}>
        <Link href="/login" replace>
          <ThemedText type="linkPrimary">Voltar para o login</ThemedText>
        </Link>
      </View>
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  header: { gap: Spacing.two, marginBottom: Spacing.two },
  links: { flexDirection: 'row', justifyContent: 'space-between' },
  footer: { alignItems: 'center' },
});

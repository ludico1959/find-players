import { Link } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import type { Schemas } from '@/api/client';
import { useSession } from '@/auth/session';
import { describeError, FormError, FormScreen } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { ChoiceChips } from '@/components/ui/choice-chips';
import { TextField } from '@/components/ui/text-field';
import { CATEGORY_OPTIONS, GENDER_OPTIONS } from '@/constants/labels';
import { Spacing } from '@/constants/theme';

type Gender = Schemas['Gender'];
type Category = Schemas['Category'];

export default function RegisterScreen() {
  const { signUp } = useSession();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [gender, setGender] = useState<Gender | null>(null);
  const [category, setCategory] = useState<Category | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  // Ao editar um campo, some o erro dele.
  function edit<T>(key: string, set: (v: T) => void) {
    return (v: T) => {
      set(v);
      setFields(({ [key]: _, ...rest }) => rest);
    };
  }

  // Mesmas regras da API, conferidas antes de enviar para dar retorno imediato.
  function validate() {
    const f: Record<string, string> = {};
    if (!name.trim()) f.name = 'obrigatório';
    if (!/^\S+@\S+\.\S+$/.test(email.trim())) f.email = 'email inválido';
    if (password.length < 8) f.password = 'mínimo de 8 caracteres';
    if (!gender) f.gender = 'escolha uma opção';
    if (!category) f.category = 'escolha sua categoria';
    return f;
  }

  async function submit() {
    const f = validate();
    setFields(f);
    if (Object.keys(f).length > 0) {
      setError('Confira os campos destacados.');
      return;
    }
    setError(null);
    setLoading(true);
    try {
      await signUp({
        name: name.trim(),
        email: email.trim(),
        password,
        gender: gender!,
        category: category!,
      });
    } catch (e) {
      const d = describeError(e);
      setError(d.message);
      setFields(d.fields);
      setLoading(false);
    }
  }

  return (
    <FormScreen>
      <View style={styles.header}>
        <ThemedText type="subtitle" themeColor="primary">
          Criar conta
        </ThemedText>
        <ThemedText themeColor="textSecondary">
          Seu gênero e sua categoria definem de quais jogos você pode participar.
        </ThemedText>
      </View>

      <FormError message={error} />

      <TextField
        label="Nome"
        value={name}
        onChangeText={edit('name', setName)}
        autoComplete="name"
        error={fields.name}
      />
      <TextField
        label="Email"
        value={email}
        onChangeText={edit('email', setEmail)}
        autoCapitalize="none"
        autoComplete="email"
        keyboardType="email-address"
        textContentType="emailAddress"
        error={fields.email}
      />
      <TextField
        label="Senha"
        value={password}
        onChangeText={edit('password', setPassword)}
        secureTextEntry
        autoComplete="new-password"
        textContentType="newPassword"
        hint="Mínimo de 8 caracteres"
        error={fields.password}
      />
      <ChoiceChips
        label="Gênero"
        options={GENDER_OPTIONS}
        value={gender}
        onChange={edit('gender', setGender)}
        error={fields.gender}
      />
      <ChoiceChips
        label="Categoria"
        options={CATEGORY_OPTIONS}
        value={category}
        onChange={edit('category', setCategory)}
        hint="A é o nível mais alto e E o de quem está começando. Você poderá entrar em jogos da sua categoria, uma acima ou uma abaixo."
        error={fields.category}
      />

      <Button title="Criar conta" onPress={submit} loading={loading} />

      <View style={styles.footer}>
        <ThemedText type="small" themeColor="textSecondary">
          Já tem conta?
        </ThemedText>
        <Link href="/login" replace>
          <ThemedText type="linkPrimary">Entrar</ThemedText>
        </Link>
      </View>
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  header: { gap: Spacing.two, marginBottom: Spacing.two },
  footer: {
    flexDirection: 'row',
    justifyContent: 'center',
    alignItems: 'center',
    gap: Spacing.two,
  },
});

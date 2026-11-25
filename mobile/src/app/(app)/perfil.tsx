import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { changePassword, deleteAccount, updateProfile } from '@/api/account';
import type { Schemas } from '@/api/client';
import { useSession } from '@/auth/session';
import { describeError, FormError } from '@/components/form-screen';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { ChoiceChips } from '@/components/ui/choice-chips';
import { TextField } from '@/components/ui/text-field';
import { CATEGORY_OPTIONS, GENDER_OPTIONS, genderLabel } from '@/constants/labels';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { confirm } from '@/utils/confirm';

type Mode = 'view' | 'edit' | 'password' | 'delete';

// Perfil: dados do jogador, editar, trocar senha, excluir conta e sair.
export default function ProfileScreen() {
  const { user, signOut } = useSession();
  const theme = useTheme();
  const [mode, setMode] = useState<Mode>('view');
  const [notice, setNotice] = useState<string | null>(null);
  if (!user) return null;

  function done(message: string) {
    setMode('view');
    setNotice(message);
  }
  function open(m: Mode) {
    setMode(m);
    setNotice(null);
  }

  return (
    <Screen>
      <ThemedText type="subtitle">Perfil</ThemedText>

      {notice && (
        <View accessibilityRole="alert" style={[styles.notice, { borderColor: theme.success }]}>
          <ThemedText type="small" themeColor="success">
            {notice}
          </ThemedText>
        </View>
      )}

      {mode === 'edit' ? (
        <EditProfile onDone={() => done('Perfil atualizado.')} onCancel={() => setMode('view')} />
      ) : (
        <View style={[styles.card, { backgroundColor: theme.backgroundElement }]}>
          <Row label="Nome" value={user.name} />
          <Row label="Email" value={user.email} />
          <Row label="Gênero" value={genderLabel(user.gender)} />
          <Row label="Categoria" value={user.category} />
        </View>
      )}

      {mode === 'password' && (
        <ChangePassword
          onDone={() => done('Senha alterada. Os outros aparelhos precisam entrar de novo.')}
          onCancel={() => setMode('view')}
        />
      )}
      {mode === 'delete' && <DeleteAccount onCancel={() => setMode('view')} />}

      {mode === 'view' && (
        <View style={styles.actions}>
          <Button title="Editar perfil" variant="outline" onPress={() => open('edit')} />
          <Button title="Trocar senha" variant="outline" onPress={() => open('password')} />
          <Button title="Sair" variant="outline" onPress={signOut} />
          <Button title="Excluir conta" variant="danger" onPress={() => open('delete')} />
        </View>
      )}
    </Screen>
  );
}

type Gender = Schemas['Gender'];
type Category = Schemas['Category'];

function EditProfile({ onDone, onCancel }: { onDone: () => void; onCancel: () => void }) {
  const { user, setUser } = useSession();
  const [name, setName] = useState(user!.name);
  const [gender, setGender] = useState<Gender>(user!.gender);
  const [category, setCategory] = useState<Category>(user!.category);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function save() {
    if (!name.trim()) {
      setFields({ name: 'obrigatório' });
      return;
    }
    setLoading(true);
    setError(null);
    try {
      setUser(await updateProfile({ name: name.trim(), gender, category }));
      onDone();
    } catch (e) {
      const d = describeError(e);
      setError(d.message);
      setFields(d.fields);
      setLoading(false);
    }
  }

  return (
    <View style={styles.form}>
      <FormError message={error} />
      <TextField label="Nome" value={name} onChangeText={setName} error={fields.name} />
      <ChoiceChips
        label="Gênero"
        options={GENDER_OPTIONS}
        value={gender}
        onChange={setGender}
        error={fields.gender}
      />
      <ChoiceChips
        label="Categoria"
        options={CATEGORY_OPTIONS}
        value={category}
        onChange={setCategory}
        hint="Não é possível mudar gênero ou categoria se isso tirar você de algum jogo em que já está inscrito."
        error={fields.category}
      />
      <Button title="Salvar" onPress={save} loading={loading} />
      <Button title="Voltar" variant="outline" onPress={onCancel} disabled={loading} />
    </View>
  );
}

function ChangePassword({ onDone, onCancel }: { onDone: () => void; onCancel: () => void }) {
  const { replaceToken } = useSession();
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [repeat, setRepeat] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  async function save() {
    const f: Record<string, string> = {};
    if (!current) f.current_password = 'obrigatório';
    if (next.length < 8) f.new_password = 'mínimo de 8 caracteres';
    else if (next !== repeat) f.repeat = 'as senhas não conferem';
    setFields(f);
    if (Object.keys(f).length > 0) return;

    setLoading(true);
    setError(null);
    try {
      const { token } = await changePassword(current, next);
      // A troca invalida os tokens antigos; este aparelho passa a usar o novo.
      await replaceToken(token);
      onDone();
    } catch (e) {
      const d = describeError(e);
      setError(d.message);
      setFields(d.fields);
      setLoading(false);
    }
  }

  return (
    <View style={styles.form}>
      <ThemedText type="smallBold">Trocar senha</ThemedText>
      <FormError message={error} />
      <TextField
        label="Senha atual"
        value={current}
        onChangeText={setCurrent}
        secureTextEntry
        autoComplete="current-password"
        error={fields.current_password}
      />
      <TextField
        label="Nova senha"
        value={next}
        onChangeText={setNext}
        secureTextEntry
        autoComplete="new-password"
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
      <Button title="Trocar senha" onPress={save} loading={loading} />
      <Button title="Voltar" variant="outline" onPress={onCancel} disabled={loading} />
    </View>
  );
}

function DeleteAccount({ onCancel }: { onCancel: () => void }) {
  const { signOut } = useSession();
  const theme = useTheme();
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [loading, setLoading] = useState(false);

  async function remove() {
    if (!password) {
      setFieldError('obrigatório');
      return;
    }
    const ok = await confirm(
      'Excluir conta',
      'Esta ação não pode ser desfeita. Excluir mesmo assim?',
      'Excluir',
    );
    if (!ok) return;

    setLoading(true);
    setError(null);
    try {
      await deleteAccount(password);
      await signOut();
    } catch (e) {
      const d = describeError(e);
      setError(d.message);
      setFieldError(d.fields.password);
      setLoading(false);
    }
  }

  return (
    <View style={[styles.form, styles.danger, { borderColor: theme.danger }]}>
      <ThemedText type="smallBold" themeColor="danger">
        Excluir conta
      </ThemedText>
      <ThemedText type="small">
        Os jogos que você organiza serão cancelados (os inscritos são avisados), você sai dos jogos
        em que está inscrito e seus dados pessoais são apagados. Não dá para desfazer.
      </ThemedText>
      <FormError message={error} />
      <TextField
        label="Confirme com sua senha"
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        autoComplete="current-password"
        error={fieldError}
      />
      <Button title="Excluir minha conta" variant="danger" onPress={remove} loading={loading} />
      <Button title="Voltar" variant="outline" onPress={onCancel} disabled={loading} />
    </View>
  );
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <View style={styles.row}>
      <ThemedText type="small" themeColor="textSecondary">
        {label}
      </ThemedText>
      <ThemedText type="smallBold">{value}</ThemedText>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderRadius: Spacing.three, padding: Spacing.three, gap: Spacing.three },
  row: { gap: Spacing.half },
  actions: { gap: Spacing.three },
  form: { gap: Spacing.three },
  danger: { borderWidth: 1.5, borderRadius: Spacing.three, padding: Spacing.three },
  notice: { borderLeftWidth: 4, paddingVertical: Spacing.two, paddingHorizontal: Spacing.three },
});

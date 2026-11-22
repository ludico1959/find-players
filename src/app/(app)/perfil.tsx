import { StyleSheet, View } from 'react-native';

import { useSession } from '@/auth/session';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { Button } from '@/components/ui/button';
import { genderLabel } from '@/constants/labels';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

// Perfil: por enquanto mostra os dados e permite sair.
// Editar perfil, trocar senha e excluir conta vêm numa etapa seguinte.
export default function ProfileScreen() {
  const { user, signOut } = useSession();
  const theme = useTheme();
  if (!user) return null;

  return (
    <Screen>
      <ThemedText type="subtitle">Perfil</ThemedText>
      <View style={[styles.card, { backgroundColor: theme.backgroundElement }]}>
        <Row label="Nome" value={user.name} />
        <Row label="Email" value={user.email} />
        <Row label="Gênero" value={genderLabel(user.gender)} />
        <Row label="Categoria" value={user.category} />
      </View>
      <Button title="Sair" variant="outline" onPress={signOut} />
    </Screen>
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
});

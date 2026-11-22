import { DefaultTheme, SplashScreen, Stack, ThemeProvider } from 'expo-router';

import { SessionProvider, useSession } from '@/auth/session';
import { Colors } from '@/constants/theme';

// Mantém a tela de abertura até sabermos se há usuário logado.
SplashScreen.preventAutoHideAsync();

const navigationTheme = {
  ...DefaultTheme,
  colors: {
    ...DefaultTheme.colors,
    primary: Colors.light.primary,
    background: Colors.light.background,
    card: Colors.light.background,
    text: Colors.light.text,
    border: Colors.light.border,
  },
};

export default function RootLayout() {
  return (
    <ThemeProvider value={navigationTheme}>
      <SessionProvider>
        <RootNavigator />
      </SessionProvider>
    </ThemeProvider>
  );
}

// Rotas protegidas: sem sessão só existem login e cadastro; com sessão, só o app.
// Quando a sessão muda (login, cadastro, sair, token vencido), o Expo Router troca de tela sozinho.
function RootNavigator() {
  const { user, isLoading } = useSession();

  if (isLoading) return null;
  SplashScreen.hide();

  return (
    <Stack screenOptions={{ headerShown: false }}>
      <Stack.Protected guard={!!user}>
        <Stack.Screen name="(app)" />
        <Stack.Screen
          name="evento/[id]"
          options={{
            headerShown: true,
            title: 'Detalhes do jogo',
            headerBackTitle: 'Voltar',
            headerTintColor: Colors.light.primary,
            headerStyle: { backgroundColor: Colors.light.background },
            headerShadowVisible: false,
          }}
        />
      </Stack.Protected>
      <Stack.Protected guard={!user}>
        <Stack.Screen name="login" />
        <Stack.Screen name="register" />
      </Stack.Protected>
    </Stack>
  );
}

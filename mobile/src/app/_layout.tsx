import { DefaultTheme, SplashScreen, Stack, ThemeProvider } from 'expo-router';

import { SessionProvider, useSession } from '@/auth/session';
import { Colors } from '@/constants/theme';
import { InAppNotifications } from '@/realtime/notifications';
import { RealtimeProvider } from '@/realtime/realtime';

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

// Telas abertas por cima das abas, com cabeçalho e botão de voltar.
const withHeader = {
  headerShown: true,
  headerBackTitle: 'Voltar',
  headerTintColor: Colors.light.primary,
  headerStyle: { backgroundColor: Colors.light.background },
  headerShadowVisible: false,
};

export default function RootLayout() {
  return (
    <ThemeProvider value={navigationTheme}>
      <SessionProvider>
        <RealtimeProvider>
          <RootNavigator />
        </RealtimeProvider>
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
    <>
      <Stack screenOptions={{ headerShown: false }}>
        <Stack.Protected guard={!!user}>
          <Stack.Screen name="(app)" />
          <Stack.Screen name="evento/[id]" options={{ ...withHeader, title: 'Detalhes do jogo' }} />
          <Stack.Screen name="novo-jogo" options={{ ...withHeader, title: 'Criar jogo' }} />
          <Stack.Screen name="editar-jogo/[id]" options={{ ...withHeader, title: 'Editar jogo' }} />
        </Stack.Protected>
        <Stack.Protected guard={!user}>
          <Stack.Screen name="login" />
          <Stack.Screen name="register" />
          <Stack.Screen name="recuperar-senha" />
        </Stack.Protected>
      </Stack>
      {/* Avisos dentro do app (substituem as notificações push), por cima de qualquer tela. */}
      {user && <InAppNotifications />}
    </>
  );
}

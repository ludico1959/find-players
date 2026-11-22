import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

// Guarda pequenos valores (o token JWT) de forma persistente:
// - Android/iOS: expo-secure-store (armazenamento criptografado do sistema)
// - Web: localStorage (o expo-secure-store não funciona no navegador)

export async function getItem(key: string): Promise<string | null> {
  if (Platform.OS === 'web') {
    try {
      return typeof localStorage === 'undefined' ? null : localStorage.getItem(key);
    } catch {
      return null;
    }
  }
  return SecureStore.getItemAsync(key);
}

export async function setItem(key: string, value: string | null): Promise<void> {
  if (Platform.OS === 'web') {
    try {
      if (value === null) localStorage.removeItem(key);
      else localStorage.setItem(key, value);
    } catch {
      // localStorage indisponível (ex.: navegação privada): a sessão só dura até fechar a aba.
    }
    return;
  }
  if (value === null) await SecureStore.deleteItemAsync(key);
  else await SecureStore.setItemAsync(key, value);
}

import { Platform } from 'react-native';

// Endereço da API do Find Players.
//
// - Expo Web (navegador): http://localhost:8080
// - Emulador Android: http://10.0.2.2:8080 (o "localhost" do computador visto de dentro do emulador)
// - Celular físico ou servidor: defina EXPO_PUBLIC_API_URL no arquivo .env
//   (ex.: EXPO_PUBLIC_API_URL=http://192.168.0.10:8080) e reinicie o `npx expo start`.
const defaultUrl = Platform.OS === 'android' ? 'http://10.0.2.2:8080' : 'http://localhost:8080';

export const API_URL = (process.env.EXPO_PUBLIC_API_URL ?? defaultUrl).replace(/\/$/, '');

// Endereço do WebSocket (tempo real): mesmo servidor, trocando http por ws.
export const WS_URL = API_URL.replace(/^http/, 'ws') + '/ws';

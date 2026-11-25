# Find Players — app

App (React Native + Expo) do Find Players: encontrar parceiros e completar jogos de beach tennis.
A API fica no repositório irmão [`find-players`](../find-players).

## Rodar

Pré-requisitos: Node.js (via `nvm`) e a API rodando (`docker compose up -d` em `../find-players`).

```bash
npm install
npx expo start --web     # navegador: http://localhost:8081
npx expo start --android # emulador Android
```

Endereço da API (`src/api/config.ts`): `http://localhost:8080` no navegador e `http://10.0.2.2:8080`
no emulador Android. Para um celular de verdade, crie `.env.local` com
`EXPO_PUBLIC_API_URL=http://IP-DO-COMPUTADOR:8080` e reinicie o `expo start`.

## Comandos

| Comando | O que faz |
|---|---|
| `npm run typecheck` | Verifica os tipos (TypeScript) |
| `npm run lint` | Verifica o estilo do código |
| `npm run api:types` | Regenera `src/api/schema.d.ts` a partir de `../find-players/api/openapi.yaml` |

## Tempo real e avisos

O app mantém uma conexão WebSocket com a API (`/ws`) enquanto o usuário está logado:

- **Telas sempre atualizadas:** calendário, "Meus jogos" e detalhes do jogo recarregam sozinhos
  quando algo muda (indicador "online" (verde) / "offline" (branco) no calendário). Se a conexão cair, o app reconecta e
  recarrega as telas.
- **Avisos dentro do app** (no lugar das notificações push): uma faixa no topo de qualquer tela
  quando algo envolve o usuário — abriu vaga para quem estava na espera, jogo cancelado ou
  alterado, alguém entrou/saiu de um jogo que ele organiza. Tocar abre o jogo.
  Só funcionam com o app aberto.

Por que não push: exige uma *development build* do Expo num Android e credenciais do
Expo/Firebase. A API já envia push; integrá-lo ao app é trabalho futuro
(decisão registrada em `../find-players/docs/PLANO_TCC.md`).

## Organização

- `src/app/` — telas (Expo Router): `login`, `register` e o grupo `(app)` com as abas, só para quem está logado
- `src/api/` — cliente da API e tipos gerados do OpenAPI
- `src/auth/` — sessão (token guardado com `expo-secure-store`; `localStorage` na web)
- `src/realtime/` — WebSocket (`realtime.tsx`) e avisos dentro do app (`notifications.tsx`)
- `src/components/` — componentes reutilizáveis (`ui/`: botão, campo, filtros)
- `src/constants/theme.ts` — paleta "praia ao meio-dia" (mar, areia e bola)

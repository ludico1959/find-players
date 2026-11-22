# Plano do TCC — Find Players

Passo a passo do que falta para concluir o TCC, a partir do backend pronto.
Marque os itens (`[x]`) conforme for concluindo.

## ✅ Concluído: backend

API em Go + PostgreSQL (Ports and Adapters, Docker Compose): cadastro e login, jogos,
inscrições, lista de espera, locais pré-cadastrados, notificações push (prontas na API, não
usadas pelo app — ver decisão abaixo), tempo real (WebSocket), recuperação de senha, testes automatizados (unitários, integração, contrato
OpenAPI e smoke com 100 verificações) e documentação (Swagger em `/docs`).
Detalhes em [ROADMAP.md](ROADMAP.md) e [ARQUITETURA.md](ARQUITETURA.md).

## 1. Frontend (React Native)

- [x] Preparar o ambiente: Node.js 26 LTS (via `nvm`) e Expo Web
- [x] Celular com o app **Expo Go** (mesmo Wi-Fi do computador; `EXPO_PUBLIC_API_URL` com o IP do computador em `find-players-app/.env.local`)
- [x] Criar/organizar o projeto do app: `../find-players-app` (Expo SDK 58, TypeScript, Expo Router)
- [x] Apontar o app para a API: `src/api/config.ts` escolhe `http://localhost:8080` (web) ou `http://10.0.2.2:8080` (Android); `EXPO_PUBLIC_API_URL` sobrescreve. Cliente em `src/api/client.ts`; tipos gerados do OpenAPI com `npm run api:types`
- [x] Integrar as telas, uma por vez:
  - [x] Paleta "praia ao meio-dia" (mar `#0B6E79`, areia `#FAF6EE`, bola `#FF8A1F`) em `src/constants/theme.ts`, só tema claro
  - [x] Cadastro e login (token no `expo-secure-store`; `localStorage` na web), sessão validada com `GET /me`, rotas protegidas, perfil com "Sair"
  - [x] Calendário de jogos, com filtros e locais (`GET /events`, `GET /venues`): agrupado por dia, busca, "Só jogos que posso jogar", filtros de local/categoria/gênero, puxar para atualizar
  - [x] Detalhes do jogo: entrar, sair (até 2h antes), lista de espera, inscritos; organizador remove jogador
  - [x] Criar e editar jogo (local escolhido da lista, enviado em `venue_id`); organizador cancela com motivo
  - [x] Meus jogos e perfil (editar, trocar senha, excluir conta)
  - [x] Recuperar senha (código aparece em `docker compose logs api`)
  - [x] Atualização em tempo real (`ws://.../ws?token=...`): calendário, meus jogos e detalhes se atualizam sozinhos; reconexão automática
  - [x] Avisos dentro do app, no lugar das notificações push (ver decisão abaixo)
- [x] Testar o fluxo completo no celular (22/11/2026)

> **Decisão (22/11/2026): avisos dentro do app em vez de notificações push.**
> O push exige uma *development build* do Expo instalada num Android (não funciona no navegador
> nem no Expo Go), além de credenciais do Expo/Firebase. Para o escopo do TCC, o app mostra
> **avisos dentro do próprio app**, recebidos pelo WebSocket que já existia: uma faixa no topo de
> qualquer tela quando algo envolve o usuário (vaga aberta para quem estava na espera, jogo
> cancelado ou alterado, alguém entrou ou saiu de um jogo que ele organiza); tocar abre o jogo.
> **Limitação:** só com o app aberto — o que acontecer com ele fechado aparece no estado atual
> de "Meus jogos", mas sem aviso. O envio de push **continua implementado na API**
> (`PUSH_DRIVER`, `PUT /me/push-tokens`); integrá-lo ao app fica como trabalho futuro.

## 2. Ajustes finais do backend

- [ ] Cadastrar os locais reais (nova migração) e desativar os de exemplo — receita no README
- [ ] Configurar email real (SMTP) para a recuperação de senha
- [x] Criar dados de demonstração para a apresentação: `scripts/seed.sh` (senha `demo1234`)
- [ ] Na véspera da apresentação: zerar o banco e rodar o seed de novo (os jogos do seed são marcados para os dias seguintes à execução):
  `docker compose down -v && docker compose up -d && scripts/seed.sh`

## 3. Publicação

- [ ] Publicar a API num servidor (VPS com Docker Compose) com HTTPS (ex.: Caddy)
- [ ] Gerar o app Android (APK via Expo/EAS) e instalar em celulares de teste

## 4. Validação com usuários

- [ ] Pedir para alguns jogadores de beach tennis usarem o app
- [ ] Coletar opiniões com um questionário curto (ex.: SUS — escala de usabilidade — ou perguntas próprias)
- [ ] Corrigir o que for encontrado

## 5. Escrita da monografia

- [ ] **Introdução:** problema (achar parceiros e completar jogos), objetivos, justificativa
- [ ] **Referencial teórico:** apps semelhantes, arquitetura Ports and Adapters, REST, WebSocket (tempo real e avisos dentro do app)
- [ ] **Metodologia:** etapas, ferramentas, como os testes foram feitos
- [ ] **Desenvolvimento:** requisitos, regras de negócio, arquitetura, banco de dados, telas (aproveitar `ARQUITETURA.md` e seus diagramas); explicar a troca do push por avisos dentro do app
- [ ] **Resultados:** testes automatizados (100 verificações, contrato da API) e avaliação dos usuários
- [ ] **Conclusão e trabalhos futuros:** notificações push no app (a API já envia), histórico de notificações, confirmação de email, avaliação de jogadores, chat

## 6. Apresentação

- [ ] Slides: problema → solução → arquitetura → demonstração → resultados
- [ ] Demonstração ao vivo com os dados prontos (e um vídeo gravado de reserva)
- [ ] Ensaiar e preparar respostas para a banca, por exemplo:
  - Por que Go?
  - Como o sistema evita duas pessoas na mesma vaga? (trava da linha do evento no banco, `SELECT ... FOR UPDATE`)
  - Como garante que os locais são seguros? (lista fechada de locais pré-cadastrados)

---

**Próximo passo:** testar no Android (etapa 1) e ajustes finais do backend (etapa 2).

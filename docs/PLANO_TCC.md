# Plano do TCC — Find Players

Passo a passo do que falta para concluir o TCC, a partir do backend pronto.
Marque os itens (`[x]`) conforme for concluindo.

## ✅ Concluído: backend

API em Go + PostgreSQL (Ports and Adapters, Docker Compose): cadastro e login, jogos,
inscrições, lista de espera, locais pré-cadastrados, notificações push, tempo real
(WebSocket), recuperação de senha, testes automatizados (unitários, integração, contrato
OpenAPI e smoke com 100 verificações) e documentação (Swagger em `/docs`).
Detalhes em [ROADMAP.md](ROADMAP.md) e [ARQUITETURA.md](ARQUITETURA.md).

## 1. Frontend (React Native)

- [x] Preparar o ambiente: Node.js 26 LTS (via `nvm`) e Expo Web
- [ ] Emulador Android (Android Studio) — pode ficar para depois; necessário para push
- [x] Criar/organizar o projeto do app: `../find-players-app` (Expo SDK 58, TypeScript, Expo Router)
- [x] Apontar o app para a API: `src/api/config.ts` escolhe `http://localhost:8080` (web) ou `http://10.0.2.2:8080` (Android); `EXPO_PUBLIC_API_URL` sobrescreve. Cliente em `src/api/client.ts`; tipos gerados do OpenAPI com `npm run api:types`
- [ ] Integrar as telas, uma por vez:
  - [x] Paleta "praia ao meio-dia" (mar `#0B6E79`, areia `#FAF6EE`, bola `#FF8A1F`) em `src/constants/theme.ts`, só tema claro
  - [x] Cadastro e login (token no `expo-secure-store`; `localStorage` na web), sessão validada com `GET /me`, rotas protegidas, perfil com "Sair"
  - [x] Calendário de jogos, com filtros e locais (`GET /events`, `GET /venues`): agrupado por dia, busca, "Só jogos que posso jogar", filtros de local/categoria/gênero, puxar para atualizar
  - [x] Detalhes do jogo: entrar, sair (até 2h antes), lista de espera, inscritos; organizador remove jogador
  - [x] Criar e editar jogo (local escolhido da lista, enviado em `venue_id`); organizador cancela com motivo
  - [x] Meus jogos e perfil (editar, trocar senha, excluir conta)
  - [x] Recuperar senha (código aparece em `docker compose logs api`)
  - [x] Atualização em tempo real (`ws://.../ws?token=...`): calendário, meus jogos e detalhes se atualizam sozinhos; reconexão automática
  - [ ] Notificações push (exige *development build* do Expo e `PUSH_DRIVER=expo`)
- [ ] Testar o fluxo completo no emulador/celular

## 2. Ajustes finais do backend

- [ ] Cadastrar os locais reais (nova migração) e desativar os de exemplo — receita no README
- [ ] Configurar email real (SMTP) para a recuperação de senha
- [x] Criar dados de demonstração para a apresentação: `scripts/seed.sh` (senha `demo1234`)

## 3. Publicação

- [ ] Publicar a API num servidor (VPS com Docker Compose) com HTTPS (ex.: Caddy)
- [ ] Gerar o app Android (APK via Expo/EAS) e instalar em celulares de teste

## 4. Validação com usuários

- [ ] Pedir para alguns jogadores de beach tennis usarem o app
- [ ] Coletar opiniões com um questionário curto (ex.: SUS — escala de usabilidade — ou perguntas próprias)
- [ ] Corrigir o que for encontrado

## 5. Escrita da monografia

- [ ] **Introdução:** problema (achar parceiros e completar jogos), objetivos, justificativa
- [ ] **Referencial teórico:** apps semelhantes, arquitetura Ports and Adapters, REST, WebSocket, notificações push
- [ ] **Metodologia:** etapas, ferramentas, como os testes foram feitos
- [ ] **Desenvolvimento:** requisitos, regras de negócio, arquitetura, banco de dados, telas (aproveitar `ARQUITETURA.md` e seus diagramas)
- [ ] **Resultados:** testes automatizados (100 verificações, contrato da API) e avaliação dos usuários
- [ ] **Conclusão e trabalhos futuros:** confirmação de email, histórico de notificações, avaliação de jogadores, chat

## 6. Apresentação

- [ ] Slides: problema → solução → arquitetura → demonstração → resultados
- [ ] Demonstração ao vivo com os dados prontos (e um vídeo gravado de reserva)
- [ ] Ensaiar e preparar respostas para a banca, por exemplo:
  - Por que Go?
  - Como o sistema evita duas pessoas na mesma vaga? (trava da linha do evento no banco, `SELECT ... FOR UPDATE`)
  - Como garante que os locais são seguros? (lista fechada de locais pré-cadastrados)

---

**Próximo passo:** etapa 1 (frontend).

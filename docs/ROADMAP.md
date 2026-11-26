# Roadmap do backend — Find Players

## Status

| Fase | Descrição | Status |
|------|-----------|--------|
| 1 | Esqueleto do projeto, docker-compose, Postgres, migrações, `/health` | ✅ Concluída (commit `7d28d85`) |
| 2 | Autenticação: cadastro, login, JWT, middleware | ✅ Concluída |
| 3 | Eventos e inscrições + regras de negócio + testes unitários | ✅ Concluída |
| 4 | Notificações push (Expo Push) | ✅ Concluída |
| 4.1 | Lista de espera, remoção de jogador, motivo de cancelamento, prazo de 2h, perfil e conta | ✅ Concluída |
| 5 | Tempo real (WebSocket): vagas atualizadas na tela aberta | ✅ Concluída |
| 6 | Documentação da API (OpenAPI/Swagger) | ✅ Concluída |
| 7 | Recuperação de senha, filtros "elegíveis" e busca, revogação de sessões, limite de tentativas, timeouts, CI com -race e govulncheck | ✅ Concluída |
| 7.1 | Locais pré-cadastrados (lista fechada) no lugar do endereço em texto livre | ✅ Concluída |

## Valores de domínio

- **Gênero do usuário:** `masculino`, `feminino`
- **Gênero do evento:** `masculino`, `feminino`, `misto`, `livre` (confirmado pelo frontend)
- **Categoria (nível):** `A`, `B`, `C`, `D`, `E` (usuário e evento; confirmado pelo frontend)

## Fase 2 — Autenticação ✅

Formato de erro padrão: `{"error": {"code": "...", "message": "...", "fields": {...}}}`
(422 validação, 409 email duplicado, 401 credenciais/token, 400 JSON inválido).
Header: `Authorization: Bearer <token>`. Token expira em `JWT_TTL` (padrão 7 dias).


- `POST /auth/register` — nome, email, senha, gênero, categoria
- `POST /auth/login` — retorna token JWT
- `GET /me` — dados do usuário autenticado
- Hash de senha com bcrypt (port `PasswordHasher`)
- Emissão/validação de JWT (port `TokenIssuer`)
- Repositório de usuários em Postgres (port `UserRepository`)
- Middleware HTTP que injeta o usuário autenticado no contexto
- Testes unitários dos casos de uso com repositórios falsos

## Fase 3 — Eventos e inscrições ✅

Rotas (todas exigem `Authorization: Bearer`):
- `GET /events?from=&to=&category=&gender=` — calendário; datas em RFC 3339; padrão: próximos 31 dias, máx. 93; omite cancelados
- `POST /events` — cria; `"join": true` inscreve o criador
- `GET /events/{id}` — detalhes + `participants`
- `PUT /events/{id}` — edita (só o criador)
- `DELETE /events/{id}` — cancela (soft delete: `status = cancelled`)
- `POST /events/{id}/registrations` — inscreve o usuário logado
- `DELETE /events/{id}/registrations/me` — sai do evento
- `GET /me/events` — `{created: [...], joined: [...]}`, inclui cancelados

Cada evento retorna `allowed_categories`, `registered_count`, `spots_left`, `is_registered` e, no misto, `spots_left_by_gender`.

Regras (em `internal/domain/event.go`):
- Gênero: `masculino`/`feminino` só aceitam o próprio gênero; `livre` aceita todos;
  `misto` = duplas de 1 homem + 1 mulher → `max_players` par e ≥ 4, cada gênero ocupa no máx. metade das vagas
- Data deve ser futura; não é possível entrar/sair/editar após o início
- Só o criador edita/cancela; edição não pode deixar inscritos "sobrando" (vagas ou gênero)
- Categoria: o jogador entra em eventos da própria categoria, uma acima ou uma abaixo
  (ex.: jogador C → eventos B, C, D). Vale também para o criador com `join: true`.
  Editar a categoria do evento não pode deixar inscritos fora da faixa. Resposta traz `allowed_categories`.

Concorrência: `withLockedEvent` (adapter Postgres) trava o evento com `SELECT ... FOR UPDATE`
e executa a regra de domínio dentro da transação. O teste de integração
`TestIntegration_ConcurrentJoins_NeverOverbook` dispara 20 inscrições simultâneas num misto de
4 vagas: com a trava entram exatamente 2 homens + 2 mulheres; sem a trava, entraram 7–9.

## Fase 4 — Push ✅

> **Uso no app (decisão de 22/11/2026):** o app **não** integra o push. No lugar dele, mostra
> avisos dentro do próprio app, recebidos pelo WebSocket (fase 5), porque o push exige uma
> *development build* do Expo instalada num Android. A API continua enviando push normalmente
> (com `PUSH_DRIVER=log`, só no log); integrar ao app é trabalho futuro. Detalhes em
> `docs/PLANO_TCC.md`.

Rotas:
- `PUT /me/push-tokens` `{"token": "ExponentPushToken[...]"}` — chamar após login (idempotente; um usuário pode ter vários aparelhos)
- `DELETE /me/push-tokens` `{"token": "..."}` — chamar no logout

Quem recebe:
| Mudança | Destinatários | Exemplo |
|---|---|---|
| Jogo criado | jogadores elegíveis (gênero + faixa de categoria), exceto o criador | "Novo jogo C · Misto" / "sáb 21/11 às 19:00 em Quadras da Praça — 3 vagas" |
| Alguém entrou | criador (se não foi ele) | "Nova inscrição" ou "Jogo completo!" |
| Alguém saiu | criador (se não foi ele) | "Saída no seu jogo" |
| Jogo editado / cancelado | inscritos, exceto quem fez a ação | "Jogo alterado" / "Jogo cancelado" |

`data` de cada push: `{"type": "...", "event_id": "..."}` — o app usa para abrir a tela do evento.

Arquitetura:
- `EventService` publica `domain.EventChange` na porta `ChangePublisher` **após** a confirmação no banco
- `dispatch.AsyncPublisher`: fila em memória + worker; nunca bloqueia a requisição; drena a fila no shutdown
- `app.PushNotifier` (um `ChangeHandler`) decide destinatários e texto
- Adapters `push.ExpoSender` (lotes de 100, remove tokens `DeviceNotRegistered`) e `push.LogSender`
- Config: `PUSH_DRIVER=expo|log`, `EXPO_ACCESS_TOKEN` (opcional), `APP_TIMEZONE` (padrão America/Sao_Paulo)

Limitações conhecidas: fila em memória (mudanças pendentes se perdem se o processo cair);
recibos de entrega do Expo (push receipts) não são consultados; sem preferências de notificação por usuário.

## Fase 4.1 — Situações de cancelamento e conta ✅

Rotas novas (todas com Bearer):
- `DELETE /events/{id}` aceita corpo opcional `{"reason": "Previsão de chuva"}` (máx. 200), exibido em `cancel_reason` e no push
- `DELETE /events/{id}/registrations/{userId}` — organizador remove um inscrito (a qualquer momento antes do início)
- `POST /events/{id}/waitlist` — entra na lista de espera (só quando não há vaga para o usuário: `event_has_spots` caso contrário)
- `DELETE /events/{id}/waitlist/me` — sai da lista de espera
- `PATCH /me` `{name?, gender?, category?}` — recusa mudança que deixe o jogador incompatível com jogos futuros em que está inscrito
- `PUT /me/password` `{current_password, new_password}`
- `DELETE /me` `{password}` — exclusão de conta
- `GET /events/{id}` traz `waitlist` (com `position`); eventos trazem `waitlist_count`, `is_waitlisted`, `cancel_reason`
- `GET /me/events` traz também `waitlisted`

Regras:
- **Prazo para desistir:** até 2h antes do início (`leave_deadline_passed`). O organizador pode remover jogadores depois disso.
- **Lista de espera:** ordem de chegada. Quando abre vaga (saída, remoção, aumento de vagas na edição), os primeiros
  elegíveis da fila entram automaticamente **na mesma transação** e recebem push "Abriu vaga!". No misto, a vaga de um
  gênero vai para o primeiro da fila daquele gênero.
- **Cancelamento:** avisa inscritos e lista de espera, com o motivo.
- **Exclusão de conta (LGPD):** cancela os eventos futuros criados pelo usuário (motivo "o organizador excluiu a conta"),
  retira-o dos jogos futuros (sem o prazo de 2h; vagas vão para a fila) e **anonimiza** o registro
  (nome "Usuário removido", email substituído, senha apagada, tokens e filas removidos). O histórico de jogos passados
  continua consistente e o email fica livre para novo cadastro. Tokens JWT da conta excluída deixam de funcionar.

Arquitetura: `EventRepository.Mutate` trava o evento, carrega `domain.EventState` (evento + inscritos + fila) e aplica a
`domain.Mutation` devolvida pelas regras do domínio — substituiu `Update/Register/Unregister`.

## Fase 5 — Tempo real (WebSocket) ✅

Conexão: `GET /ws` com `Authorization: Bearer <jwt>` (React Native: `new WebSocket(url, null, {headers})`)
ou `?token=<jwt>`.

Cliente → servidor:
```json
{"type": "subscribe",   "event_ids": ["<uuid>", "..."]}   // eventos exibidos na tela (máx. 500)
{"type": "subscribe",   "all": true}                       // tela do calendário: todas as mudanças
{"type": "unsubscribe", "event_ids": ["..."]}              // ou {"all": true}
```

Servidor → cliente:
```json
{"type": "subscribed", "event_ids": [...], "all": false}
{"type": "event_changed", "change": "player_joined", "actor_id": "...", "target_id": "...", "event": { ...mesmo formato da API... }}
{"type": "error", "message": "..."}
```

`change`: `event_created`, `event_updated`, `event_cancelled`, `player_joined`, `player_left`, `player_removed`,
`waitlist_joined`, `waitlist_left`, `waitlist_promoted`. O `event` não traz `is_registered`/`is_waitlisted`
(dependem de quem consulta): o app compara `actor_id`/`target_id` com o próprio ID (ex.: `waitlist_promoted`
com `actor_id` = eu → fui promovido).

Arquitetura: `httpadapter.Hub` é mais um `ChangeHandler` do `AsyncPublisher` (ao lado do push). Uma mensagem é
serializada uma vez e enviada a quem assina o evento. Ping a cada 30s; cliente lento (32 mensagens pendentes) é
desconectado sem travar os demais; no desligamento, `srv.RegisterOnShutdown(hub.Close)` fecha as conexões com
`GoingAway` (o app deve reconectar com backoff e recarregar a tela).

Ferramenta de teste/demonstração: `go run ./cmd/wscat -token <jwt> [-events id1,id2] [-for 30s]`.

Limitação: o hub vive na memória do processo — com várias instâncias da API seria preciso um barramento
compartilhado (ex.: Postgres LISTEN/NOTIFY ou Redis pub/sub).

## Fase 6 — Documentação (OpenAPI) ✅

- Especificação: `api/openapi.yaml` (OpenAPI 3.0), embutida no binário.
- `GET /docs`: Swagger UI (carregado da CDN jsDelivr) para explorar e testar as rotas
  — use "Authorize" com o token do login. `GET /openapi.yaml`: a especificação crua
  (serve para gerar cliente TypeScript no app, ex.: `openapi-typescript`).
- A documentação não pode ficar desatualizada sem quebrar os testes:
  - `TestRoutesMatchOpenAPI` (unitário): toda rota do router está na especificação e vice-versa;
    rotas públicas batem com `security: []`. O router é uma tabela (`Deps.routes()`), fonte única das rotas.
  - `TestContract_AllRoutesMatchOpenAPI` (integração, `internal/server`): percorre todas as rotas
    contra a API real (Postgres) — sucessos e erros — e valida cada resposta contra a especificação:
    status documentado, campos obrigatórios, tipos, enums e nenhum campo não documentado.
    Também acusa rota documentada que o teste não exercitou.
  - Validado por mutação: remover um campo, um valor de enum, trocar um status ou renomear uma rota
    na especificação faz os testes falharem.
- `internal/server`: a montagem da aplicação saiu do `main.go` para que o teste de contrato use exatamente
  a mesma composição da API em produção.

## Fase 7 — Recuperação de senha, busca e segurança ✅

- **Esqueci minha senha:** `POST /auth/password/forgot {email}` → sempre `204` (não revela se o email
  existe). Envia um código de 6 dígitos (`crypto/rand`) válido por 15 min; o banco guarda só o
  SHA-256 do código (`password_resets`, um pedido por usuário). Pedidos repetidos em menos de 1 min
  não geram novo email. `POST /auth/password/reset {email, code, new_password}` → `200 {token, user}`;
  código errado/vencido/usado → `400 invalid_reset_code`. Cada tentativa é contada num `UPDATE` atômico
  antes da comparação (tempo constante): no máximo 5 por código, mesmo com requisições em paralelo.
- **Email:** porta `Mailer`; adaptadores `mail.SMTPMailer` (STARTTLS na 587, TLS na 465, timeout 15 s,
  proteção contra injeção de cabeçalho, assunto/corpo UTF-8) e `mail.LogMailer` (dev/CI). `MAIL_DRIVER`.
- **Sessões revogadas na troca de senha:** `users.password_changed_at`; `Authenticate` recusa tokens com
  `iat` anterior à troca (precisão de segundos). `PUT /me/password` passou a responder `200 {token}`
  com um token novo para o aparelho atual (antes: `204`). A data vem do relógio da aplicação, o
  mesmo que emite os tokens, para não revogar o token novo por diferença de relógio com o banco.
- **Calendário:** `?eligible=true` (só eventos cujo gênero e categoria aceitam o usuário; lotados
  continuam, por causa da lista de espera); `?q=` busca no local e na descrição sem diferenciar
  maiúsculas nem acentos (extensão `unaccent`; `%` e `_` escapados); resposta ganhou `truncated`
  (mais de 500 eventos no intervalo).
- **Limite de tentativas:** por IP, só tentativas que falharam contam (login `401`, reset `400`; pedir
  código conta sempre). Balde de fichas em memória: `AUTH_ATTEMPT_LIMIT` (padrão 20) a cada 15 min →
  `429 too_many_attempts` + `Retry-After`. `TRUST_PROXY=true` lê o IP de `X-Forwarded-For` (último valor).
- **Servidor:** `ReadTimeout` 15 s, `WriteTimeout` 30 s, `IdleTimeout` 120 s (além de `ReadHeaderTimeout`
  5 s). O WebSocket remove os prazos no upgrade (`http.ResponseController`).
- **Configuração:** `JWT_SECRET` sem valor padrão no compose (antes havia um segredo público de
  desenvolvimento); `config.Load` com testes (100%).
- **CI:** `go test -race`, `govulncheck`; Dependabot (Go, Actions, Docker).
- Migração `000006_password_reset_search`.

## Fase 7.1 — Locais pré-cadastrados ✅

Decisão: o local do jogo deixa de ser texto livre e passa a ser escolhido de uma **lista fechada**
(garante que o jogo acontece num lugar conhecido/seguro). Google Maps ficou de fora.

- Tabela `venues` (`id` slug estável, nome, endereço, bairro, cidade, `active`), cadastrada **só por
  migração** (não há papel de administrador). Migração `000007_venues` traz 4 **locais de exemplo**
  (`exemplo-...`), desativados pela migração `000008_locais_rio_grande`, que cadastra as arenas de Rio Grande/RS.
- `events.location` (texto) foi substituída por `events.venue_id` (FK, `ON DELETE RESTRICT`: um local
  em uso não pode ser apagado, só desativado). Eventos antigos foram para `m9-arena-do-mestre`.
- `GET /venues`: locais ativos em ordem alfabética. Evento: entrada `venue_id`, resposta `venue {id, name,
  address, neighborhood, city}`. Local inexistente ou desativado → `422` em `venue_id`; um evento num local
  desativado continua editável, mas não dá para criar evento novo nele nem mudar um evento para ele.
- Calendário: filtro `venue_id`; a busca `q` procura no nome, bairro e cidade do local e na descrição.
- Notificações usam o nome do local ("... em Quadras da Praça").
- Porta `VenueRepository`, caso de uso `VenueUseCases` (implementado por `EventService`). O local é
  buscado **antes** da transação de edição (que trava o evento), para não ocupar duas conexões do pool.

## Como rodar

```bash
make up                      # sobe db + migrações + api (ou: docker compose up -d --build)
curl localhost:8080/health
make down
```

Testes: `go test ./...` (unitários) e, com o banco no ar,
`TEST_DATABASE_URL=postgres://findplayers:findplayers@localhost:5432/findplayers?sslmode=disable go test ./...`
(inclui integração dos repositórios e o teste de contrato OpenAPI). Regressão: `scripts/smoke.sh`
(antes, `cp .env.example .env` e defina `JWT_SECRET`; veja o README).
Documentação: http://localhost:8080/docs

Observação: o `make` não está instalado nesta máquina (`sudo apt install make`). O Go está em `/usr/local/go/bin` — adicione ao PATH se `go` não for encontrado.

# Documentação técnica — Find Players (backend)

Este documento explica **como a aplicação funciona por dentro**: a arquitetura, o papel de cada
arquivo, o banco de dados, a autenticação, as notificações, o tempo real, os containers Docker,
as variáveis de ambiente e a estratégia de testes.

Documentos complementares:

| Documento | Conteúdo |
|---|---|
| `README.md` | instalação, execução, rotas |
| `docs/ROADMAP.md` | fases do projeto e regras de negócio decididas |
| `docs/CI.md` | o pipeline de integração contínua |
| `docs/POSTMAN.md` | testes manuais com Postman |
| `api/openapi.yaml` / http://localhost:8080/docs | contrato da API (rotas, campos, erros) |

> Os diagramas usam [Mermaid](https://mermaid.js.org/). O GitHub os desenha automaticamente; no
> VS Code, instale a extensão *Markdown Preview Mermaid Support*.

---

## Sumário

1. [Visão geral](#1-visão-geral)
2. [Ports and Adapters na prática](#2-ports-and-adapters-na-prática)
3. [Mapa de pastas e arquivos](#3-mapa-de-pastas-e-arquivos)
4. [O caminho de uma requisição](#4-o-caminho-de-uma-requisição)
5. [Domínio: entidades e regras](#5-domínio-entidades-e-regras)
6. [Banco de dados](#6-banco-de-dados)
7. [Autenticação e segurança](#7-autenticação-e-segurança)
8. [Camada HTTP](#8-camada-http)
9. [Notificações push](#9-notificações-push)
10. [Tempo real (WebSocket)](#10-tempo-real-websocket)
11. [Inicialização e desligamento](#11-inicialização-e-desligamento)
12. [Docker e containers](#12-docker-e-containers)
13. [Variáveis de ambiente](#13-variáveis-de-ambiente)
14. [Testes](#14-testes)
15. [Ferramentas de apoio](#15-ferramentas-de-apoio)
16. [Decisões de projeto e limitações](#16-decisões-de-projeto-e-limitações)
17. [Glossário](#17-glossário)

---

## 1. Visão geral

O backend é uma **API HTTP/JSON** que permite a jogadores de beach tennis criar partidas
("eventos"), se inscrever, entrar em lista de espera e ser avisados de mudanças.

| Item | Tecnologia |
|---|---|
| Linguagem | Go 1.27 |
| Banco de dados | PostgreSQL 17 (driver `pgx/v5`) |
| Migrações | golang-migrate (arquivos SQL em `migrations/`) |
| Autenticação | JWT HS256 (`golang-jwt/jwt/v5`) + senhas com bcrypt (`golang.org/x/crypto`) |
| Tempo real | WebSocket (`coder/websocket`) |
| Notificações | Expo Push API (chamada HTTP) na API; no app, avisos pelo WebSocket (seção [9.4](#94-uso-no-app-avisos-pelo-websocket)) |
| Documentação da API | OpenAPI 3.0 + Swagger UI |
| Execução | Docker Compose (Postgres + migrações + API) |
| Testes de contrato | `getkin/kin-openapi` |

O roteamento HTTP usa apenas a biblioteca padrão (`net/http`, com os padrões `"MÉTODO /caminho/{id}"`
do Go 1.22+) — não há framework web.

```mermaid
flowchart LR
    App["App React Native<br/>(Expo)"] -- "REST (JSON) + JWT" --> API
    App -- "WebSocket /ws" --> API
    API["API Go<br/>(container api)"] -- "SQL (pgx)" --> DB[("PostgreSQL<br/>(container db)")]
    API -. "HTTPS (push: implementado,<br/>não usado pelo app)" .-> Expo["Expo Push API"]
    Expo -. "push" .-> Phone["Celulares"]
```

---

## 2. Ports and Adapters na prática

### 2.1 A ideia

A arquitetura **Ports and Adapters** (também chamada de **Arquitetura Hexagonal**, proposta por
Alistair Cockburn) separa a aplicação em:

- **Núcleo**: as regras de negócio e os casos de uso. Não sabe que existe HTTP, PostgreSQL ou Expo.
- **Portas**: interfaces que definem **como o núcleo conversa com o mundo externo**.
  - **Portas de entrada** (*driving ports*): o que a aplicação **oferece** (ex.: "inscrever jogador").
  - **Portas de saída** (*driven ports*): o que a aplicação **precisa** (ex.: "salvar inscrição").
- **Adaptadores**: implementações concretas que ligam as portas a uma tecnologia.
  - **De entrada**: recebem estímulos de fora e chamam o núcleo (HTTP, WebSocket).
  - **De saída**: são chamados pelo núcleo para acessar recursos (Postgres, Expo, bcrypt, JWT).

A regra central é a **regra de dependência**: o código-fonte só depende **para dentro**. O núcleo
nunca importa um adaptador; os adaptadores importam o núcleo (as portas e o domínio).

O benefício: trocar uma tecnologia (ex.: Expo → Firebase, Postgres → outro banco, HTTP → gRPC)
exige escrever um novo adaptador, **sem mexer nas regras de negócio** — e as regras podem ser
testadas sem banco nem rede.

### 2.2 Como está organizado aqui

```mermaid
flowchart LR
    subgraph IN["Adaptadores de entrada"]
        HTTP["adapters/http<br/>REST, Swagger"]
        HUB["adapters/http · Hub<br/>WebSocket"]
    end

    subgraph CORE["Núcleo"]
        UC["ports/usecases.go<br/>(portas de entrada)"]
        APP["app<br/>(casos de uso)"]
        DOM["domain<br/>(entidades e regras)"]
        OUT["ports/ports.go<br/>(portas de saída)"]
    end

    subgraph OUTA["Adaptadores de saída"]
        PG["adapters/postgres"]
        PUSH["adapters/push<br/>Expo / log"]
        SEC["adapters/security<br/>bcrypt / JWT"]
        DISP["adapters/dispatch<br/>fila assíncrona"]
    end

    HTTP --> UC
    HUB --> UC
    APP -. implementa .-> UC
    APP --> OUT
    APP --> DOM
    PG -. implementa .-> OUT
    PUSH -. implementa .-> OUT
    SEC -. implementa .-> OUT
    DISP -. implementa .-> OUT
    DISP --> APP
    DISP --> HUB

    SERVER["server<br/>(composition root)"] -.monta.-> IN & CORE & OUTA
```

Setas cheias = "depende de / chama"; pontilhadas = "implementa a interface".

### 2.3 Dependências reais entre pacotes

Verificável com `go list -f '{{join .Imports " "}}' ./internal/<pacote>`:

| Pacote | Importa (do projeto) | Bibliotecas externas | Camada |
|---|---|---|---|
| `domain` | — | — | núcleo |
| `ports` | `domain` | — | núcleo (contratos) |
| `app` | `domain`, `ports` | — | núcleo (casos de uso) |
| `adapters/http` | `domain`, `ports`, `api` | `coder/websocket` | adaptador de entrada |
| `adapters/postgres` | `domain` | `pgx` | adaptador de saída |
| `adapters/push` | `domain`, `ports` | — (`net/http`) | adaptador de saída |
| `adapters/security` | `domain` | `golang-jwt`, `x/crypto/bcrypt` | adaptador de saída |
| `adapters/dispatch` | `domain`, `ports` | — | adaptador de saída |
| `config` | — | — | infraestrutura |
| `server` | todos | `pgx` | composition root |

Observações:
- O núcleo (`domain`, `ports`, `app`) **não importa nenhuma biblioteca externa**.
- Nenhum adaptador importa outro adaptador. Só o `server` conhece todos.
- O adaptador HTTP **não importa `app`**: ele conhece só as interfaces de `ports/usecases.go`.
- Cada adaptador tem um arquivo `ports.go` com linhas como
  `var _ ports.EventRepository = (*EventRepository)(nil)`: se a implementação deixar de cumprir a
  interface, a **compilação** falha naquele arquivo.

### 2.4 As portas

**Portas de entrada** (`internal/ports/usecases.go`) — implementadas por `internal/app`:

| Interface | Métodos | Implementação |
|---|---|---|
| `Authenticator` | `Authenticate(token) → userID` | `app.AuthService` |
| `AuthUseCases` | `Authenticator` + `Register`, `Login`, `GetUser` | `app.AuthService` |
| `PasswordResetUseCases` | `RequestPasswordReset`, `ResetPassword` | `app.PasswordResetService` |
| `AccountUseCases` | `UpdateProfile`, `ChangePassword` (devolve token novo), `DeleteAccount` | `app.AccountService` |
| `EventUseCases` | `Create`, `Get`, `List`, `MyEvents`, `Update`, `Cancel`, `Join`, `Leave`, `RemovePlayer`, `JoinWaitlist`, `LeaveWaitlist` | `app.EventService` |
| `VenueUseCases` | `ListVenues` | `app.EventService` |
| `PushTokenUseCases` | `Register`, `Unregister` | `app.PushTokenService` |

Tipos de retorno dos casos de uso também ficam em `ports`: `AuthResult` (token + usuário),
`EventDetails` (evento + inscritos + fila), `EventPage` (eventos + `Truncated`), `MyEvents`
(criados, inscritos, em espera).

**Portas de saída** (`internal/ports/ports.go`) — implementadas pelos adaptadores:

| Interface | Para quê | Implementação |
|---|---|---|
| `UserRepository` | criar, buscar, atualizar (inclusive senha + data da troca) e anonimizar usuários | `postgres.UserRepository` |
| `VenueRepository` | locais pré-cadastrados: `List` (ativos) e `FindByID` | `postgres.VenueRepository` |
| `PasswordResetRepository` | pedidos de recuperação de senha; `UseAttempt` conta tentativas de forma atômica | `postgres.PasswordResetRepository` |
| `Mailer` | enviar email | `mail.SMTPMailer`, `mail.LogMailer` |
| `EventRepository` | criar, buscar, listar eventos; **`Mutate`** (alteração transacional) | `postgres.EventRepository` |
| `PushTokenRepository` | tokens dos aparelhos; tokens por usuários ou por público-alvo | `postgres.PushTokenRepository` |
| `PushSender` | enviar notificações; validar o formato do token | `push.ExpoSender`, `push.LogSender` |
| `PasswordHasher` | gerar e comparar hash de senha | `security.BcryptHasher` |
| `TokenIssuer` | emitir e validar tokens de acesso (`Parse` devolve o ID e a data de emissão) | `security.JWTIssuer` |
| `ChangePublisher` | publicar "algo mudou num evento" | `dispatch.AsyncPublisher` |
| `ChangeHandler` | consumir essas mudanças | `app.PushNotifier`, `http.Hub` |

---

## 3. Mapa de pastas e arquivos

```
find-players/
├── api/                     contrato OpenAPI (embutido no binário)
├── cmd/
│   ├── api/                 executável da API
│   └── wscat/               cliente WebSocket de linha de comando
├── internal/                código da aplicação (o Go impede importação por outros módulos)
│   ├── domain/              entidades e regras de negócio
│   ├── ports/               interfaces (portas de entrada e saída)
│   ├── app/                 casos de uso
│   ├── adapters/
│   │   ├── http/            REST, WebSocket, Swagger, middlewares
│   │   ├── postgres/        repositórios
│   │   ├── push/            Expo e log
│   │   ├── mail/            SMTP e log
│   │   ├── security/        bcrypt e JWT
│   │   └── dispatch/        fila assíncrona de mudanças
│   ├── config/              leitura das variáveis de ambiente
│   └── server/              composition root
├── migrations/              SQL versionado do banco
├── scripts/smoke.sh         teste de regressão de ponta a ponta
├── postman/                 coleção do Postman
├── docs/                    documentação
├── .github/workflows/ci.yml pipeline de CI
├── Dockerfile, docker-compose.yml, .dockerignore, .env.example, Makefile
└── go.mod, go.sum           módulo Go e dependências (com hashes)
```

Convenção: arquivos `*_test.go` contêm testes e não entram no binário.

### 3.1 `internal/domain` — o coração das regras

Não importa nada além da biblioteca padrão. Não sabe de banco, HTTP ou JSON.

| Arquivo | Conteúdo |
|---|---|
| `user.go` | `User`; `Gender` (`masculino`, `feminino`); `Category` (A–E) com `CanPlayIn` (mesma categoria, uma acima ou uma abaixo) e `AllowedPlayers`; `NewUserInput.Validate` (nome, email, senha 8 caracteres a 72 bytes); `NormalizeEmail` (minúsculas, sem espaços); `UserUpdate` e `WithUpdate` (edição parcial do perfil); `ValidateNewPassword` |
| `event.go` | `Event` (com contadores calculados: homens, mulheres, categorias dos inscritos, fila, "o usuário que consulta está inscrito?"); `EventGender` (`masculino`, `feminino`, `misto`, `livre`) e `Allows`; `SpotsLeft`/`SpotsLeftFor` (vagas totais e por gênero no misto); **`CheckCanJoin`** (todas as regras de elegibilidade); `CheckCanManage` (só o criador, evento aberto e futuro); `EventInput.Validate`; `Apply` (aplica edição recusando incompatibilidades com os inscritos); `EventFilter` (filtros, busca `Query`, `OnlyEligible`, `Limit`) com `Normalize` (intervalo padrão 31 dias, máximo 93; busca até 100 caracteres) e **`RestrictTo`** (traduz "eventos em que este usuário pode jogar" em listas de gêneros e categorias); `AcceptsProfileChange` |
| `event_state.go` | **`EventState`** e **`Mutation`**: as operações que alteram inscrições (`Join`, `JoinWaitlist`, `LeaveWaitlist`, `Leave`, `ForceLeave`, `Remove`, `Edit`, `Cancel`) e a promoção automática da fila (`promote`). Constante `LeaveDeadline = 2h`. Ver [5.4](#54-o-padrão-eventstate--mutation) |
| `notification.go` | `ChangeType` (tipos de mudança: `event_created`, `player_joined`...), `EventChange` (o que mudou, quem fez, quem foi afetado), `PushMessage`, `Audience` (quem deve saber de um evento novo) |
| `password_reset.go` | `PasswordReset` (pedido de recuperação: hash do código, tentativas, validade), constantes (6 dígitos, 15 min, 5 tentativas, 1 min entre envios), `ValidResetCodeFormat`, `Email` e `PasswordResetEmail` (texto do email) |
| `venue.go` | `Venue` (local pré-cadastrado: id estável, nome, endereço, bairro, cidade, ativo), `ValidVenueID` (formato do id) e as mensagens de erro do campo `venue_id` |
| `text.go` | `HasControlChars`: recusa caracteres de controle em textos livres |
| `errors.go` | erros de negócio como valores (`ErrEventFull`, `ErrLeaveDeadline`...), `ValidationError` (erros por campo) e o `validator` auxiliar |

### 3.2 `internal/ports` — os contratos

| Arquivo | Conteúdo |
|---|---|
| `usecases.go` | portas de entrada e seus tipos (seção [2.4](#24-as-portas)) |
| `ports.go` | portas de saída (seção [2.4](#24-as-portas)) |

### 3.3 `internal/app` — os casos de uso

Orquestram: buscam dados pelas portas, aplicam regras do domínio, persistem, publicam mudanças.

| Arquivo | Conteúdo |
|---|---|
| `auth.go` | `AuthService`: `Register` (valida, faz hash, cria, emite token), `Login` (compara senha; usa um hash fictício quando o email não existe, para o tempo de resposta não revelar quais emails estão cadastrados), `Authenticate` (valida o token, confirma que a conta ainda existe **e** que a senha não foi trocada depois da emissão do token), `GetUser` |
| `password_reset.go` | `PasswordResetService`: `RequestPasswordReset` (gera o código com `crypto/rand`, guarda o SHA-256, envia o email; resposta igual para email inexistente) e `ResetPassword` (conta a tentativa, compara em tempo constante, troca a senha, descarta o código, emite token) — seção [7.8](#78-recuperação-de-senha) |
| `account.go` | `AccountService`: `UpdateProfile` (recusa mudar gênero/categoria se ficar incompatível com jogos futuros em que está inscrito), `ChangePassword` (exige a senha atual; grava a data da troca, o que revoga os tokens antigos, e devolve um token novo), `DeleteAccount` (exige a senha; cancela eventos criados, retira dos jogos, anonimiza) |
| `events.go` | `EventService`: todos os casos de uso de eventos. Na criação e na edição confere o local (`findVenue` antes da transação; `checkVenueActive` dentro dela, comparando com o local atual do evento travado). `ListVenues`. `List` resolve `eligible` (carrega o usuário e chama `RestrictTo`) e pede 501 eventos para saber se precisa marcar `truncated`. O método interno **`mutate`** é o padrão de toda alteração: chama `EventRepository.Mutate`, recarrega o evento e publica as mudanças (incluindo uma `waitlist_promoted` por pessoa promovida). Também `WithdrawUser` (usado na exclusão de conta) e `ActiveRegistrations` |
| `notifier.go` | `PushNotifier` (um `ChangeHandler`): decide **quem recebe qual notificação** para cada tipo de mudança (seção [9](#9-notificações-push)), formata datas no fuso configurado ("sáb 21/11 às 19:00") e remove tokens inválidos |
| `push_tokens.go` | `PushTokenService`: valida o token pelo `PushSender.ValidToken` e salva/remove |
| `ports.go` | asserções de que os serviços implementam as portas de entrada |

### 3.4 `internal/adapters/http` — adaptador de entrada

| Arquivo | Conteúdo |
|---|---|
| `router.go` | `Deps` (dependências recebidas: só interfaces); **tabela de rotas** `routes()` — fonte única das rotas, com marcação `public` e `undocumented`; `limitedIf` (rotas com limite de tentativas); `NewRouter` (aplica `requireAuth` às rotas protegidas, o limite de tentativas às marcadas e o log a todas); `/health`; middleware de log (`statusRecorder`, com `Hijack` para o WebSocket passar) |
| `auth_handlers.go` | `POST /auth/register`, `POST /auth/login`, `GET /me`; middleware **`requireAuth`** (extrai o Bearer, chama `Authenticator`, coloca o ID do usuário no contexto); `userIDFrom(ctx)`; formato JSON do usuário |
| `account_handlers.go` | `PATCH /me`, `PUT /me/password` (→ `{token}`), `DELETE /me` |
| `venue_handlers.go` | `GET /venues` |
| `password_reset_handlers.go` | `POST /auth/password/forgot` e `POST /auth/password/reset` |
| `ratelimit.go` | **`attemptLimiter`**: limite de tentativas que falharam por IP (seção [7.9](#79-limite-de-tentativas)) |
| `event_handlers.go` | rotas de eventos, inscrições e fila; conversão JSON ↔ domínio (`eventResponse`, com `spots_left`, `allowed_categories`, `spots_left_by_gender` no misto); leitura de filtros da query string (`from`, `to`, `category`, `gender`, `venue_id`, `eligible`, `q`); `venueResponse`; IDs que não são UUID → 404 |
| `push_handlers.go` | `PUT/DELETE /me/push-tokens` |
| `realtime.go` | **`Hub`** do WebSocket (seção [10](#10-tempo-real-websocket)); remove os prazos de leitura/escrita do servidor no upgrade |
| `docs.go` | `GET /docs` (página do Swagger UI) e `GET /openapi.yaml` |
| `respond.go` | `writeJSON`; **`writeError`** (tabela erro de domínio → status HTTP + código estável); `decodeJSON` (JSON estrito: campos desconhecidos são rejeitados, limite de 1 MiB, um único objeto); `decodeOptionalJSON` |
| `ports.go` | asserção de que o `Hub` implementa `ChangeHandler` |

### 3.5 `internal/adapters/postgres` — persistência

| Arquivo | Conteúdo |
|---|---|
| `db.go` | `NewPool`: pool de conexões `pgxpool` (máx. 10 conexões, ociosas fecham em 5 min) e teste de conexão (`Ping`, 5 s) |
| `user_repository.go` | CRUD de usuários; email duplicado (erro Postgres `23505`) → `ErrEmailTaken`; contas excluídas (`deleted_at`) nunca são retornadas; `UpdatePassword` grava também `password_changed_at`; `Anonymize` |
| `venue_repository.go` | `List` (só ativos, por nome) e `FindByID` (ativos ou não) |
| `password_reset_repository.go` | `Find`, `Save` (upsert: novo código zera as tentativas), `UseAttempt` (`UPDATE ... WHERE attempts < máx RETURNING`), `Delete` |
| `event_repository.go` | `selectEvents` (consulta que agrega contadores e junta o local, `JOIN venues`); `List` (filtros dinâmicos com parâmetros posicionais; `gender = ANY(...)`/`category = ANY(...)` para os elegíveis; busca com `unaccent(...) ILIKE`, escapando `%`, `_` e `\`; `LIMIT` opcional); `Create` (evento + inscrição do criador numa transação); **`Mutate`** (transação com `SELECT ... FOR UPDATE`) e `applyMutation` |
| `push_token_repository.go` | `Save` (upsert: o token passa para o último usuário que o registrou), `Delete`, `DeleteTokens`, `TokensForUsers`, `TokensForAudience` |
| `ports.go` | asserções das portas |

### 3.6 Demais adaptadores

| Arquivo | Conteúdo |
|---|---|
| `security/bcrypt.go` | `BcryptHasher` (custo padrão 10) |
| `security/jwt.go` | `JWTIssuer` (seção [7.3](#73-o-token-jwt)) |
| `mail/smtp.go` | `SMTPMailer`: SMTP com STARTTLS (porta 587) ou TLS direto (465), timeout de 15 s, assunto e corpo em UTF-8 (*quoted-printable*), recusa quebras de linha em cabeçalhos (injeção de `Bcc:`) |
| `mail/log.go` | `LogMailer`: só registra o email no log (desenvolvimento, CI) — é onde aparece o código de recuperação |
| `push/expo.go` | `ExpoSender`: POST para `https://exp.host/--/api/v2/push/send` em lotes de 100, timeout de 15 s, token de acesso opcional; devolve os tokens com `DeviceNotRegistered` |
| `push/log.go` | `LogSender`: só registra no log (desenvolvimento, CI, demonstrações) |
| `push/token.go` | `ValidExpoToken` (formato `ExponentPushToken[...]`, até 255 caracteres) e `ValidToken` dos dois senders |
| `dispatch/async.go` | `AsyncPublisher`: fila em memória (1024 posições) e um *worker* que entrega cada mudança a todos os `ChangeHandler` (seção [9.1](#91-por-que-assíncrono)) |

### 3.7 Infraestrutura e executáveis

| Arquivo | Conteúdo |
|---|---|
| `internal/config/config.go` | lê e valida as variáveis de ambiente (seção [13](#13-variáveis-de-ambiente)) |
| `internal/server/server.go` | **composition root**: cria todos os adaptadores e serviços e os conecta (seção [11](#11-inicialização-e-desligamento)) |
| `internal/server/contract_test.go` | teste de contrato OpenAPI |
| `cmd/api/main.go` | ponto de entrada: config → banco → `server.New` → servidor HTTP → desligamento gracioso |
| `cmd/wscat/main.go` | cliente WebSocket para testes e demonstrações |
| `api/openapi.yaml` + `api/embed.go` | especificação OpenAPI, embutida no binário com `//go:embed` |

---

## 4. O caminho de uma requisição

Exemplo: **Bruno se inscreve num evento** — `POST /events/{id}/registrations`.

```mermaid
sequenceDiagram
    autonumber
    participant C as App (cliente)
    participant L as logRequests
    participant A as requireAuth
    participant H as eventHandlers.join
    participant S as app.EventService
    participant R as postgres.EventRepository
    participant D as domain.EventState
    participant P as dispatch.AsyncPublisher
    participant DB as PostgreSQL

    C->>L: POST /events/{id}/registrations<br/>Authorization: Bearer JWT
    L->>A: (mede tempo e status)
    A->>S: Authenticate(jwt) — via ports.Authenticator
    S-->>A: userID (assinatura, validade e conta existente)
    A->>H: request com userID no contexto
    H->>H: valida que {id} é UUID
    H->>S: Join(eventID, userID) — via ports.EventUseCases
    S->>DB: FindByID(usuário)
    S->>R: Mutate(eventID, fn)
    R->>DB: BEGIN e SELECT ... FOR UPDATE (trava o evento)
    R->>DB: carrega evento, inscritos, fila
    R->>D: fn(estado) → st.Join(usuário, agora)
    D-->>R: Mutation{AddRegistrations:[bruno]} ou erro (ex.: ErrEventFull)
    R->>DB: INSERT registrations e COMMIT
    S->>DB: FindByID(evento) — recarrega com contadores
    S->>P: Publish(player_joined) — não bloqueia
    S-->>H: Event
    H-->>C: 201 + JSON do evento
    Note over P: em segundo plano:<br/>PushNotifier avisa o organizador<br/>Hub envia a quem acompanha o evento
```

Se o domínio devolve um erro (passo 13), a transação é desfeita (`ROLLBACK`) e o handler converte
o erro em resposta pela tabela de `respond.go` — por exemplo `ErrEventFull` → `409 {"error":{"code":"event_full",...}}`.

---

## 5. Domínio: entidades e regras

### 5.1 Entidades

```mermaid
classDiagram
    class User {
        ID
        Name
        Email
        PasswordHash
        Gender
        Category
        CreatedAt
    }
    class Event {
        ID
        CreatorID
        StartsAt
        Category
        Gender
        MaxPlayers
        Venue
        Description
        Status
        CancelReason
        MaleCount
        FemaleCount
        WaitlistCount
        SpotsLeft()
        SpotsLeftFor(gender)
        CheckCanJoin(user, now)
        CheckCanManage(userID, now)
    }
    class Venue {
        ID
        Name
        Address
        Neighborhood
        City
        Active
    }
    class Participant {
        UserID
        Name
        Gender
        Category
        RegisteredAt
    }
    class WaitlistEntry {
        UserID
        Name
        Gender
        Category
        JoinedAt
    }
    class EventState {
        Event
        Participants
        Waitlist
        Join(user, now)
        Leave(userID, now)
        Remove(actorID, targetID, now)
        JoinWaitlist(user, now)
        Edit(actorID, input, now)
        Cancel(actorID, reason, now)
    }
    class Mutation {
        UpdateEvent
        AddRegistrations
        RemoveRegistrations
        AddWaitlist
        RemoveWaitlist
        Promoted
        Removed
    }
    User "1" --> "*" Event : cria
    Venue "1" --> "*" Event : local
    Event "1" --> "*" Participant : inscritos
    Event "1" --> "*" WaitlistEntry : fila
    EventState --> Event
    EventState ..> Mutation : produz
```

Valores: `Gender` do usuário = `masculino` ou `feminino`; `Gender` do evento = `masculino`,
`feminino`, `misto` ou `livre`; `Category` = `A` a `E`; `Status` = `open` ou `cancelled`;
`MaxPlayers` de 2 a 64. `MaleCount`, `FemaleCount` e `WaitlistCount` são calculados a partir das
inscrições, não gravados.

### 5.2 Regras de elegibilidade (`Event.CheckCanJoin`)

Verificadas nesta ordem; a primeira que falhar define o erro:

| # | Regra | Erro |
|---|---|---|
| 1 | evento não pode estar cancelado | `event_cancelled` |
| 2 | evento não pode ter começado | `event_started` |
| 3 | gênero do jogador permitido no evento (`masculino`/`feminino` só o próprio; `misto` e `livre` aceitam ambos) | `gender_not_allowed` |
| 4 | categoria compatível: a do evento, uma acima ou uma abaixo (jogador C joga em B, C, D) | `category_not_allowed` |
| 5 | haver vaga | `event_full` |
| 6 | no **misto**, haver vaga **para o gênero** (cada gênero ocupa no máximo `max_players/2`) | `gender_spots_full` |

Outras regras:
- **Misto**: `max_players` par e ≥ 4 (duas duplas de 1 homem + 1 mulher).
- **Desistência**: até **2 horas** antes do início (`leave_deadline_passed`). O organizador pode
  remover jogadores a qualquer momento antes do início; a exclusão de conta ignora o prazo.
- **Lista de espera**: só quando não há vaga *para aquele usuário*; senão `event_has_spots`.
- **Edição** (`Event.Apply`): recusada se deixar inscritos incompatíveis — vagas abaixo do número
  de inscritos, gênero que exclui alguém inscrito, misto com um gênero acima da metade, categoria
  incompatível com algum inscrito (erro `422` com o campo).
- **Perfil** (`AcceptsProfileChange`): mudar gênero/categoria é recusado se tornar o jogador
  inelegível para algum jogo futuro em que está inscrito.

### 5.3 Lista de espera

- Ordem de chegada (FIFO), pela coluna `waitlist.created_at`.
- Quando abre vaga (desistência, remoção, aumento de `max_players`), **`promote`** percorre a fila
  em ordem e inscreve **cada pessoa que puder entrar naquele momento**, pulando quem não puder
  (no misto, se a vaga aberta é de homem, a primeira mulher da fila espera).
- A promoção acontece **na mesma transação** que abriu a vaga: não existe um instante em que a
  vaga fica livre para outra pessoa "furar a fila".
- Cada promovido gera uma mudança `waitlist_promoted` (push "Abriu vaga!").

### 5.4 O padrão `EventState` + `Mutation`

Problema: duas pessoas tentando a última vaga **ao mesmo tempo**. Se cada requisição lesse "1 vaga
livre" e inserisse, o evento ficaria com mais inscritos que vagas.

Solução, dividida entre domínio e adaptador:

1. O repositório abre uma transação e **trava a linha do evento** (`SELECT ... FOR UPDATE`).
   A segunda requisição **espera** a primeira terminar.
2. Com o evento travado, carrega o **estado completo** (evento, inscritos, fila) num `EventState`.
3. A operação de domínio (ex.: `st.Join`) aplica as regras **em memória** e devolve uma
   **`Mutation`** — a descrição do que mudar (`AddRegistrations`, `RemoveWaitlist`...).
4. O repositório traduz a `Mutation` em `INSERT`/`DELETE`/`UPDATE` e faz `COMMIT`.

Vantagens:
- **Todas as regras ficam no domínio**, testáveis sem banco (`event_state_test.go`).
- O adaptador só sabe **travar, carregar e gravar** — não decide nada.
- Concorrência resolvida de forma simples e verificada por teste de integração (várias inscrições
  simultâneas na última vaga: exatamente uma vence).

---

## 6. Banco de dados

### 6.1 Diagrama entidade-relacionamento

```mermaid
erDiagram
    users ||--o{ events : "cria (creator_id)"
    users ||--o{ registrations : "se inscreve"
    events ||--o{ registrations : "tem inscritos"
    users ||--o{ waitlist : "espera"
    events ||--o{ waitlist : "tem fila"
    users ||--o{ push_tokens : "tem aparelhos"
    users ||--o| password_resets : "pede recuperação"
    venues ||--o{ events : "local do jogo"

    users {
        uuid id PK "gen_random_uuid()"
        text name "1 a 100 caracteres"
        text email "único (lower(email))"
        text password_hash "bcrypt, vazio se excluído"
        text gender "masculino | feminino"
        text category "A | B | C | D | E"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "NULL = conta ativa"
        timestamptz password_changed_at "NULL = nunca trocou"
    }
    events {
        uuid id PK
        uuid creator_id FK "users.id, ON DELETE CASCADE"
        timestamptz starts_at "indexado"
        text category "A | B | C | D | E"
        text gender "masculino | feminino | misto | livre"
        int max_players "2 a 64"
        text venue_id FK "venues.id, NOT NULL"
        text description "nullable, até 1000"
        text status "open | cancelled"
        text cancel_reason "nullable, até 200"
        timestamptz created_at
        timestamptz updated_at
    }
    registrations {
        uuid event_id PK,FK
        uuid user_id PK,FK
        timestamptz created_at "ordem de inscrição"
    }
    waitlist {
        uuid event_id PK,FK
        uuid user_id PK,FK
        timestamptz created_at "ordem na fila (clock_timestamp)"
    }
    push_tokens {
        text token PK "até 255 caracteres"
        uuid user_id FK
        timestamptz created_at
        timestamptz updated_at
    }
    venues {
        text id PK "slug: exemplo-arena-centro"
        text name "1 a 200"
        text address
        text neighborhood
        text city
        boolean active "false = fora da lista"
        timestamptz created_at
    }
    password_resets {
        uuid user_id PK,FK "um pedido por usuário"
        text code_hash "SHA-256 do código"
        int attempts "0 a 5"
        timestamptz expires_at "criação + 15 min"
        timestamptz created_at
    }
```

### 6.2 Tabelas

**`users`** — contas.
- `email` tem índice **único sobre `lower(email)`**: `Ana@x.com` e `ana@x.com` são o mesmo email.
  A aplicação também normaliza para minúsculas antes de gravar.
- `gender` e `category` são restritos por `CHECK` (os valores válidos vivem no banco **e** no
  domínio; o banco é a última barreira contra dados inválidos).
- `deleted_at`: exclusão por **anonimização** (seção [7.6](#76-exclusão-de-conta-lgpd)).
- `password_changed_at`: última troca/redefinição de senha; tokens emitidos antes deixam de valer.

**`events`** — partidas.
- `creator_id` → `users.id`. Índices em `starts_at` (o calendário filtra por data) e `creator_id`.
- Cancelar **não apaga**: `status = 'cancelled'` + `cancel_reason`, para manter o histórico e
  mostrar ao jogador que o jogo foi cancelado.
- Contadores (vagas, inscritos por gênero) **não são colunas**: são calculados na consulta a partir
  de `registrations`. Assim nunca ficam dessincronizados.

**`venues`** — locais pré-cadastrados (lista fechada).
- O evento não tem endereço em texto livre: `events.venue_id` aponta para um local desta tabela.
  Assim o jogo só acontece em lugares conhecidos.
- `id` é um *slug* legível e estável (`CHECK` de formato), usado pelo app como valor de um "enum".
- Locais entram **só por migração** (não há papel de administrador). A `000007` traz 4 locais de
  exemplo, a trocar pelos reais antes do deploy (receita no README).
- Nunca apagar um local em uso (a FK é `RESTRICT`): desative (`active = false`). Ele some de
  `GET /venues` e não aceita eventos novos, mas os eventos antigos continuam válidos.

**`registrations`** — quem está inscrito em qual evento.
- Chave primária composta `(event_id, user_id)`: o banco **impede** inscrição duplicada.
- Índice em `user_id` ("meus jogos").
- `ON DELETE CASCADE` nas duas FKs.

**`waitlist`** — lista de espera; mesma estrutura de `registrations`.
- `created_at` usa `clock_timestamp()` (hora real do momento do `INSERT`). `now()` retornaria a
  hora de início da transação, igual para várias linhas da mesma transação, e a ordem da fila
  ficaria indefinida.

**`push_tokens`** — aparelhos que recebem notificações.
- Um usuário pode ter vários aparelhos; cada token pertence a **um** usuário. Se outra pessoa fizer
  login no mesmo celular, o `Save` (upsert `ON CONFLICT (token) DO UPDATE`) transfere o token.

**`password_resets`** — pedidos de "esqueci minha senha" (seção [7.8](#78-recuperação-de-senha)).
- Chave primária `user_id`: no máximo um pedido ativo por usuário; um novo pedido substitui o anterior.
- Guarda só o **hash** do código: quem ler o banco não vê códigos válidos.
- Apagado ao usar o código, ao excluir a conta (`Anonymize`) e em cascata se o usuário for removido.

### 6.3 Migrações

Ficam em `migrations/` no formato do golang-migrate: `NNNNNN_nome.up.sql` (aplica) e
`NNNNNN_nome.down.sql` (desfaz). O golang-migrate guarda a versão atual na tabela
`schema_migrations` e aplica só as que faltam.

| Versão | O que faz |
|---|---|
| 000001 `init_schema` | cria `users`, `events`, `registrations` (valores originais em inglês) |
| 000002 `gender_values_pt` | gêneros em português; acrescenta `livre` nos eventos |
| 000003 `categories_a_to_e` | categorias A–E |
| 000004 `push_tokens` | tabela `push_tokens`; remove a coluna `users.push_token` (nunca usada) |
| 000005 `waitlist_cancel_reason_account` | `events.cancel_reason`, tabela `waitlist`, `users.deleted_at` |
| 000007 `venues` | tabela `venues` com locais de exemplo; `events.location` (texto) substituída por `events.venue_id` (eventos antigos vão para `exemplo-arena-centro`; o `down` restaura o texto com o nome do local) |
| 000006 `password_reset_search` | tabela `password_resets`, `users.password_changed_at`, extensão `unaccent` (busca sem acentos) |

Regras: migração aplicada **nunca é editada** — mudanças entram numa nova migração. O CI aplica,
desfaz e reaplica todas a cada push.

Comandos (com a stack no ar):

```bash
docker compose run --rm migrate                         # aplica as pendentes
docker compose run --rm migrate -path=/migrations \
  -database="postgres://findplayers:findplayers@db:5432/findplayers?sslmode=disable" down 1   # desfaz a última
```

### 6.4 Consultas importantes

**Listagem com contadores** (`selectEvents` em `event_repository.go`): uma única consulta junta
`events`, o criador e as inscrições, e calcula por evento:

```sql
COUNT(r.user_id) FILTER (WHERE ru.gender = 'masculino')        -- homens inscritos
COUNT(r.user_id) FILTER (WHERE ru.gender = 'feminino')         -- mulheres inscritas
array_agg(DISTINCT ru.category)                                -- categorias dos inscritos
bool_or(r.user_id = $1)                                        -- quem consulta está inscrito?
(SELECT COUNT(*) FROM waitlist w WHERE w.event_id = e.id)      -- tamanho da fila
EXISTS (SELECT 1 FROM waitlist ... AND w.user_id = $1)         -- quem consulta está na fila?
```

`$1` é o ID de quem faz a consulta — por isso a mesma rota devolve `is_registered` diferente para
cada usuário. Os filtros (`from`, `to`, `category`, `gender`, criador, participante, fila) são
acrescentados como parâmetros posicionais (`$2`, `$3`...), nunca concatenando valores no SQL
(proteção contra *SQL injection*).

**Busca por texto** (`?q=`): `unaccent(v.name) ILIKE unaccent($n)`, e o mesmo no bairro e na cidade
do local e na descrição do evento.
`unaccent` remove acentos ("Praça" → "Praca") e `ILIKE` ignora maiúsculas. O texto do usuário vira
`%texto%`, com `%`, `_` e `\` escapados para não funcionarem como curingas do `LIKE`. Sem índice
(o `unaccent` não é *immutable*), mas a busca já está restrita ao intervalo de datas, que usa o
índice de `starts_at`.

**Alteração transacional** (`Mutate`): ver [5.4](#54-o-padrão-eventstate--mutation).

---

## 7. Autenticação e segurança

### 7.1 Visão geral

A API é **stateless**: não há sessão no servidor. Ao se cadastrar ou fazer login, o cliente recebe
um **JWT** e o envia em toda requisição no header `Authorization: Bearer token`.

```mermaid
sequenceDiagram
    participant App
    participant API
    participant DB
    App->>API: POST /auth/login {email, senha}
    API->>DB: busca usuário por email (minúsculo)
    API->>API: bcrypt.Compare(hash, senha)
    API->>API: emite JWT (sub = userID, exp = agora + 7 dias)
    API-->>App: {token, user}
    Note over App: guarda o token (expo-secure-store)
    App->>API: GET /events<br/>Authorization: Bearer token
    API->>API: valida assinatura, emissor, expiração
    API->>DB: confirma que a conta existe, não foi excluída<br/>e não trocou a senha depois do token
    API-->>App: 200 eventos
```

### 7.2 Cadastro e senhas

1. `NewUserInput.Validate` (domínio): nome 1–100 caracteres; email válido (até 254, normalizado
   para minúsculas); senha de **8 caracteres a 72 bytes** (72 bytes é o limite do bcrypt: além disso
   o resto seria ignorado silenciosamente); gênero e categoria válidos.
2. A senha vira hash com **bcrypt** (custo 10): algoritmo lento de propósito e com *salt* aleatório
   embutido. O banco nunca guarda a senha.
3. Email repetido: o índice único do banco gera erro `23505`, convertido para `email_taken` (409).
   Verificar no banco (em vez de "consultar e depois inserir") evita corrida entre dois cadastros
   simultâneos.

No **login**, email inexistente e senha errada devolvem a **mesma resposta**
(`invalid_credentials`). Quando o email não existe, o serviço ainda compara a senha com um hash
fictício, para que o **tempo de resposta** também seja o mesmo — senão um atacante poderia
descobrir quais emails estão cadastrados medindo o tempo.

### 7.3 O token JWT

Um JWT tem três partes em Base64 separadas por ponto: `cabeçalho.dados.assinatura`.

| Campo (claim) | Valor | Significado |
|---|---|---|
| `alg` (cabeçalho) | `HS256` | HMAC-SHA256 com chave secreta |
| `sub` | ID do usuário | de quem é o token |
| `iss` | `find-players` | quem emitiu |
| `iat` | data de emissão | |
| `exp` | emissão + `JWT_TTL` (padrão 168h = 7 dias) | expiração |

Validação (`security/jwt.go`):
- assinatura com `JWT_SECRET` (mínimo de 32 caracteres, exigido na inicialização);
- **só** o algoritmo HS256 é aceito — rejeita o ataque `alg: none` (testado);
- emissor deve ser `find-players`; expiração é **obrigatória** e conferida.

Qualquer falha resulta em `domain.ErrUnauthorized` → `401 unauthorized`.

Depois de validar o token, `AuthService.Authenticate` **consulta o banco** para confirmar que o
usuário existe e não foi excluído, e que o token foi emitido **depois** da última troca de senha
(`iat >= password_changed_at`, comparando em segundos, a precisão do `iat`). Assim, excluir a conta
ou trocar/redefinir a senha invalida os tokens antigos — ao custo de uma consulta por requisição.
Na troca de senha, o aparelho que trocou recebe um token novo na resposta. A data da troca vem do
relógio da aplicação (o mesmo que emite os tokens), não do `now()` do banco: com relógios
diferentes, o token novo poderia nascer "antes" da troca e ser recusado.

> O conteúdo do JWT é **legível** por qualquer um (Base64 não é criptografia); só não pode ser
> **alterado** sem a chave. Por isso ele contém apenas o ID do usuário. Para inspecionar um token:
> cole-o em https://jwt.io (só em ambiente de desenvolvimento).

### 7.4 Onde a autenticação é aplicada

- Rotas HTTP: o middleware **`requireAuth`** (`auth_handlers.go`) é aplicado pelo `NewRouter` a
  toda rota da tabela que não seja `public` (`/health`, `/docs`, `/openapi.yaml`, `/auth/*`).
  Ele coloca o `userID` no `context` da requisição; os handlers o leem com `userIDFrom(ctx)`.
  O ID do usuário **nunca** vem do corpo ou da URL — sempre do token.
- WebSocket: o `Hub` autentica por conta própria, aceitando o header **ou** `?token=` (alguns
  clientes WebSocket não permitem headers).
- Autorização (quem pode fazer o quê) é regra de **domínio**: `CheckCanManage` garante que só o
  criador edita, cancela ou remove jogadores (`403 forbidden`).

### 7.5 Outras proteções

| Proteção | Onde |
|---|---|
| JSON estrito: campos desconhecidos → 400 (evita, por exemplo, alguém enviar `"creator_id"` e ser ignorado silenciosamente) | `respond.go` |
| Corpo limitado a 1 MiB | `respond.go` |
| Textos livres (nome, local, descrição, motivo) e tokens de push recusam caracteres de controle (`422`): o caractere nulo não pode ser gravado no PostgreSQL e antes resultava em `500` | `domain/text.go`, `push/token.go` |
| Logs sempre em JSON, inclusive erros internos (`slog.SetDefault`), para que o CI e ferramentas de log os encontrem | `cmd/api/main.go` |
| SQL sempre parametrizado | repositórios |
| Erros internos não expõem detalhes: `500 internal_error`, e o detalhe vai só para o log | `respond.go` |
| Prazos do servidor: cabeçalho em 5 s (`ReadHeaderTimeout`, contra *Slowloris*), requisição inteira em 15 s (`ReadTimeout`), resposta em 30 s (`WriteTimeout`), conexão ociosa em 120 s (`IdleTimeout`). O WebSocket remove os seus no upgrade | `cmd/api/main.go`, `realtime.go` |
| Limite de tentativas que falharam por IP (login, recuperação de senha) | `ratelimit.go` (seção [7.9](#79-limite-de-tentativas)) |
| `JWT_SECRET` obrigatório e sem valor padrão no Compose (um segredo conhecido permitiria forjar tokens de qualquer usuário) | `docker-compose.yml`, `config.go` |
| WebSocket: mensagens de até 16 KiB, até 500 assinaturas por conexão, cliente lento é desconectado | `realtime.go` |
| Imagem Docker *distroless*, usuário não-root | `Dockerfile` |
| Senhas e segredos fora do código (variáveis de ambiente; `.env` no `.gitignore`) | `config.go` |

### 7.6 Exclusão de conta (LGPD)

`DELETE /me` com a senha:
1. cancela os eventos **futuros** criados pelo usuário (motivo "o organizador excluiu a conta"),
   notificando os inscritos;
2. retira o usuário dos jogos futuros (sem o prazo de 2h), promovendo a fila;
3. **anonimiza** o registro numa transação: nome "Usuário removido", email
   `deleted-<id>@deleted.invalid` (libera o email original para novo cadastro), hash de senha
   vazio, `deleted_at` preenchido; remove tokens de push, entradas em listas de espera e pedidos de
   recuperação de senha.

O registro não é apagado para preservar o histórico de jogos passados (as chaves estrangeiras
continuam válidas). Os tokens existentes deixam de funcionar porque `Authenticate` não encontra
mais a conta.

### 7.7 Limitações conhecidas

- Não há refresh token: após 7 dias o usuário faz login de novo.
- Não há "sair de todos os aparelhos" sem trocar a senha (o mecanismo existe: bastaria gravar
  `password_changed_at` sem mudar o hash).
- O limite de tentativas fica em memória (zera ao reiniciar; cada instância conta o seu) e só
  cobre login e recuperação; o cadastro não tem limite.
- HTTPS deve ser feito por um proxy reverso em produção (ex.: Caddy); a API fala HTTP.

### 7.8 Recuperação de senha

```mermaid
sequenceDiagram
    participant App
    participant API
    participant DB
    participant Email as Servidor SMTP
    App->>API: POST /auth/password/forgot {email}
    API->>DB: busca usuário; último pedido foi há menos de 1 min?
    API->>API: código de 6 dígitos (crypto/rand)
    API->>DB: guarda SHA-256(código), expira em 15 min, tentativas = 0
    API->>Email: "Seu código é 042517"
    API-->>App: 204 (igual se o email não existir)
    App->>API: POST /auth/password/reset {email, code, new_password}
    API->>DB: UPDATE attempts = attempts + 1 WHERE attempts < 5 RETURNING ...
    API->>API: vencido? hash confere? (comparação em tempo constante)
    API->>DB: novo hash da senha + password_changed_at; apaga o pedido
    API-->>App: 200 {token, user}
```

Decisões:
- **Código curto em vez de link:** é fácil de digitar no celular e não exige configurar *deep
  links* no app. Por ser curto (1 milhão de combinações), vale só 15 minutos e aceita só **5
  tentativas**; junto com o limite por IP, adivinhar é inviável.
- **Tentativa contada antes da comparação, num único `UPDATE`:** dez requisições em paralelo não
  conseguem fazer 10 tentativas; o banco serializa e no máximo 5 passam (testado com 20 em paralelo).
- **Resposta igual** para email cadastrado ou não (não revela quem tem conta). Observação honesta:
  o cadastro já revela (responde `email_taken`), então essa proteção é parcial — mas é o padrão
  esperado e não custa nada.
- A senha nova é validada **antes** do código: um erro de senha curta não gasta tentativa.
- Redefinir a senha **revoga as sessões abertas** (útil se a conta foi invadida) e já devolve um
  token, como o login.
- Falha no envio do email vira `500` (e fica no log): melhor o usuário saber que deve tentar de
  novo do que esperar um email que nunca chega.

### 7.9 Limite de tentativas

`ratelimit.go` implementa um **balde de fichas** (*token bucket*) por IP e por rota:

- cada IP começa com `AUTH_ATTEMPT_LIMIT` fichas (padrão 20), que voltam aos poucos
  (20 a cada 15 minutos, ou seja, 1 a cada 45 s);
- antes de executar a rota, uma ficha é **reservada**; se a tentativa **deu certo**, ela é
  **devolvida**. Logo, só falhas gastam fichas: quem digita a senha certa nunca é bloqueado, e o
  uso normal não é afetado;
- sem fichas: `429 too_many_attempts` com o cabeçalho `Retry-After` (segundos);
- o que conta como falha: login → `401`; redefinição → `400` (código errado); pedido de código →
  **todo pedido** (evita usar a API para mandar emails em massa).

Reservar antes (em vez de contar depois) impede que várias requisições simultâneas passem todas
antes de o contador subir. Atrás de um proxy reverso, todas as conexões vêm do IP do proxy; com
`TRUST_PROXY=true` o IP do cliente é lido do **último** valor de `X-Forwarded-For` (o que o proxy
acrescentou — os anteriores podem ter sido forjados pelo próprio cliente).

---

## 8. Camada HTTP

### 8.1 Tabela de rotas

`router.go` define as rotas numa **tabela** (`Deps.routes()`): método + caminho, handler, se é
pública e se está fora da especificação. O teste `TestRoutesMatchOpenAPI` compara essa tabela com
`api/openapi.yaml` — uma rota nova sem documentação (ou o contrário) quebra o build.

A lista completa de rotas está no `README.md` e em http://localhost:8080/docs.

### 8.2 Middlewares

Aplicados de fora para dentro: **`logRequests`** (todas as rotas) → **`attemptLimiter`** (login e
recuperação de senha) → **`requireAuth`** (rotas protegidas) → handler.

O log é estruturado em JSON (`log/slog`), uma linha por requisição:

```json
{"time":"...","level":"INFO","msg":"request","method":"POST","path":"/events/.../registrations","status":201,"duration":"3.2ms"}
```

### 8.3 Respostas de erro

Formato único:

```json
{"error": {"code": "event_full", "message": "evento lotado", "fields": {"campo": "mensagem"}}}
```

`writeError` converte erros de domínio usando uma tabela:

| Erro de domínio | HTTP | `code` |
|---|---|---|
| `ValidationError` | 422 | `validation_error` (com `fields`) |
| `ErrEmailTaken` | 409 | `email_taken` |
| `ErrInvalidCredentials` | 401 | `invalid_credentials` |
| `ErrUnauthorized` | 401 | `unauthorized` |
| `ErrForbidden` | 403 | `forbidden` |
| `ErrInvalidResetCode` | 400 | `invalid_reset_code` |
| (limite de tentativas, no `ratelimit.go`) | 429 | `too_many_attempts` |
| `ErrNotFound` | 404 | `not_found` |
| `ErrPlayerNotRegistered` | 404 | `player_not_registered` |
| `ErrEventCancelled`, `ErrEventStarted`, `ErrEventFull`, `ErrGenderNotAllowed`, `ErrGenderSpotsFull`, `ErrCategoryNotAllowed`, `ErrAlreadyRegistered`, `ErrNotRegistered`, `ErrLeaveDeadline`, `ErrAlreadyWaitlisted`, `ErrNotWaitlisted`, `ErrEventHasSpots` | 409 | `event_cancelled`, `event_started`, `event_full`, `gender_not_allowed`, `gender_spots_full`, `category_not_allowed`, `already_registered`, `not_registered`, `leave_deadline_passed`, `already_waitlisted`, `not_waitlisted`, `event_has_spots` |
| JSON inválido / parâmetro inválido | 400 | `invalid_json` / `invalid_query` |
| qualquer outro | 500 | `internal_error` (detalhe só no log) |

O domínio **não conhece** status HTTP: ele devolve erros de negócio, e o adaptador decide como
representá-los. Um adaptador gRPC, por exemplo, mapearia os mesmos erros para códigos gRPC.

### 8.4 Formato dos eventos

`eventResponse` (em `event_handlers.go`) é o JSON do evento. Além dos campos gravados, inclui
campos **calculados** para o app não precisar repetir regras: `registered_count`, `spots_left`,
`allowed_categories` (ex.: `["B","C","D"]`), `spots_left_by_gender` (só no misto),
`waitlist_count`, `is_registered`, `is_waitlisted`. O local vem como objeto `venue` (`id`, `name`,
`address`, `neighborhood`, `city`); na criação/edição o app envia só `venue_id`. Datas em RFC 3339 (UTC).

O calendário (`GET /events`) devolve `{events, truncated}`: no máximo 500 eventos; `truncated: true`
avisa que havia mais e que o app deve pedir um intervalo menor ou usar filtros.

---

## 9. Notificações push

### 9.1 Por que assíncrono

Enviar push depende de um serviço externo (Expo) que pode demorar ou falhar. Se isso acontecesse
dentro da requisição, a inscrição do usuário ficaria lenta ou falharia por causa da notificação.

Por isso os casos de uso apenas **publicam** uma `EventChange` no `ChangePublisher`, e o
`dispatch.AsyncPublisher`:
- coloca a mudança numa **fila em memória** (canal Go com 1024 posições) — `Publish` nunca bloqueia;
  se a fila estiver cheia, a mudança é descartada e registrada no log;
- um *worker* (goroutine) retira cada mudança e chama **todos os consumidores** registrados —
  hoje `PushNotifier` e `Hub` (WebSocket) — com timeout de 30 s e proteção contra pânico;
- no desligamento, `Close` espera a fila esvaziar.

```mermaid
flowchart LR
    S["EventService<br/>(caso de uso)"] -- "Publish(EventChange)" --> Q[["fila em memória<br/>(1024)"]]
    Q --> W["worker"]
    W --> N["PushNotifier"] --> T[("push_tokens")]
    N --> X["PushSender<br/>Expo ou log"]
    W --> H["Hub WebSocket"] --> C["clientes conectados"]
```

Esse desenho também mostra a vantagem das portas: o WebSocket entrou no projeto (fase 5) como
**mais um `ChangeHandler`**, sem nenhuma mudança nos casos de uso.

### 9.2 Quem recebe o quê (`PushNotifier.plan`)

| Mudança | Destinatários | Título |
|---|---|---|
| `event_created` | todos que **podem jogar** o evento (gênero e categoria compatíveis), exceto o criador | "Novo jogo C · Livre" |
| `player_joined` | organizador (se não foi ele) | "Nova inscrição" ou "Jogo completo!" |
| `player_left` | organizador | "Saída no seu jogo" |
| `player_removed` | o jogador removido (exceto se o organizador removeu a si mesmo) | "Você foi removido de um jogo" |
| `waitlist_promoted` | o promovido + organizador | "Abriu vaga! Você está no jogo" |
| `event_updated` | inscritos, exceto quem editou | "Jogo alterado" |
| `event_cancelled` | inscritos + lista de espera, exceto quem cancelou (inclui o motivo) | "Jogo cancelado" |
| `waitlist_joined`, `waitlist_left` | ninguém (só atualizam o WebSocket) | — |

Datas no texto usam `APP_TIMEZONE` ("sáb 21/11 às 19:00").

### 9.3 Envio pelo Expo

`ExpoSender` faz `POST https://exp.host/--/api/v2/push/send` com até 100 mensagens por requisição.
Tokens que o Expo responde como `DeviceNotRegistered` (app desinstalado) são devolvidos e o
`PushNotifier` os **apaga** do banco. Com `PUSH_DRIVER=log`, o `LogSender` só escreve no log:

```json
{"level":"INFO","msg":"push (log)","to":"ExponentPushToken[...]","title":"Jogo cancelado","body":"...","data":{"event_id":"...","type":"event_cancelled"}}
```

Para receber push, um app precisaria registrar o token do aparelho após o login
(`PUT /me/push-tokens`) e removê-lo no logout (`DELETE /me/push-tokens`).

### 9.4 Uso no app: avisos pelo WebSocket

**Decisão (22/11/2026):** o app do TCC **não usa push**. Receber push exige uma *development
build* do Expo instalada num Android (não funciona no navegador nem no Expo Go) e credenciais do
Expo/Firebase. Como o WebSocket (seção de tempo real) já entrega cada `EventChange` ao app, os
avisos são mostrados **dentro do app**, sem nenhuma mudança no backend:

- o app abre uma conexão `/ws` por sessão e se inscreve em todos os eventos (`"all": true`);
- para cada `event_changed`, decide se interessa ao usuário comparando `actor_id`/`target_id` com
  o próprio ID, `event.creator.id` com o próprio ID e o evento com a lista de "Meus jogos"
  (`GET /me/events`) — regras parecidas com a tabela da seção 9.2;
- mostra uma faixa no topo de qualquer tela ("Abriu uma vaga! Você entrou no jogo de sáb., 28/11
  às 19:00."); tocar abre o jogo.

| | Push (API) | Avisos no app (usado) |
|---|---|---|
| App fechado | recebe | não recebe (vê o estado atual ao abrir "Meus jogos") |
| Exige | *development build*, Android, credenciais Expo/Firebase | nada além do WebSocket |
| Funciona no navegador | não | sim |

O `PushNotifier`, a tabela `push_tokens` e as rotas `/me/push-tokens` continuam no backend (com
`PUSH_DRIVER=log` só escrevem no log), prontos para uma integração futura.

---

## 10. Tempo real (WebSocket)

`GET /ws` abre uma conexão persistente. O `Hub` (`realtime.go`) é ao mesmo tempo:
- **adaptador de entrada**: aceita conexões e mensagens dos clientes;
- **adaptador de saída**: implementa `ChangeHandler` e recebe as mudanças do `AsyncPublisher`.

Protocolo (mensagens JSON):

```json
// cliente → servidor
{"type": "subscribe",   "event_ids": ["<uuid>"]}      // acompanhar eventos da tela
{"type": "subscribe",   "all": true}                  // calendário: tudo
{"type": "unsubscribe", "event_ids": ["<uuid>"]}

// servidor → cliente
{"type": "subscribed", "event_ids": [...], "all": false}
{"type": "event_changed", "change": "player_joined", "actor_id": "...", "target_id": "", "event": {...}}
{"type": "error", "message": "..."}
```

Detalhes de implementação:
- Cada conexão tem duas goroutines: leitura (assinaturas) e escrita (fila de saída de 32 mensagens).
- A mensagem de cada mudança é serializada **uma vez** e enviada a todos os interessados.
- Cliente lento (fila cheia) é desconectado em vez de travar os outros.
- *Ping* a cada 30 s detecta conexões mortas.
- O evento enviado não traz `is_registered`/`is_waitlisted` (dependem de quem vê); o app compara
  `actor_id`/`target_id` com o próprio ID.
- No desligamento, as conexões são fechadas com o código `1001 Going Away`; o app deve reconectar.

---

## 11. Inicialização e desligamento

### 11.1 Composition root (`internal/server/server.go`)

É o **único lugar** onde as peças concretas são escolhidas e conectadas:

```
JWTIssuer(JWT_SECRET, JWT_TTL)
UserRepository, EventRepository, PushTokenRepository  (pool do Postgres)
PushSender = ExpoSender  ou  LogSender  (PUSH_DRIVER)
BcryptHasher
AuthService(users, hasher, jwt)
Hub(authService)
AsyncPublisher( PushNotifier(tokens, events, sender, fuso),  Hub )
EventService(events, users, publisher)
Router(Deps{ Auth, Events, Push: PushTokenService, Account: AccountService, Hub, DB })
```

Mudar uma tecnologia é mudar uma linha aqui. O teste de contrato usa este mesmo `server.New`,
garantindo que testa a montagem real.

### 11.2 Ciclo de vida (`cmd/api/main.go`)

```mermaid
sequenceDiagram
    participant OS as Docker / sistema
    participant M as main
    OS->>M: inicia o processo
    M->>M: config.Load() — falha se variável obrigatória faltar
    M->>M: postgres.NewPool + Ping
    M->>M: server.New (monta tudo)
    M->>M: http.Server.ListenAndServe (:8080)<br/>prazos: cabeçalho 5 s, leitura 15 s, escrita 30 s, ociosa 120 s
    OS->>M: SIGTERM (docker compose stop) ou Ctrl+C
    M->>M: srv.Shutdown (10 s): para de aceitar conexões, espera requisições em andamento
    M->>M: Hub.Close: fecha WebSockets (GoingAway)
    M->>M: publisher.Close: processa as mudanças pendentes (push)
    M->>M: pool.Close: fecha conexões com o banco
```

A ordem importa: primeiro param as **entradas** (HTTP, WebSocket), depois se esvazia a fila de
**saída**, por último o banco.

O binário embute a base de fusos horários (`import _ "time/tzdata"`), porque a imagem distroless
não tem `/usr/share/zoneinfo`.

---

## 12. Docker e containers

### 12.1 `Dockerfile` (build em duas etapas)

```dockerfile
FROM golang:1.27-alpine AS build        # etapa 1: imagem com o compilador Go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download                     # baixa dependências (camada em cache)
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot   # etapa 2: imagem final mínima
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
```

- **Multi-stage**: o compilador fica só na etapa 1; a imagem final tem apenas o binário.
- `COPY go.mod go.sum` antes do código: se só o código mudou, o Docker reaproveita a camada com as
  dependências baixadas (build mais rápido).
- `CGO_ENABLED=0`: binário estático, sem depender de bibliotecas C do sistema.
- `-trimpath -ldflags="-s -w"`: remove caminhos locais e símbolos de depuração (binário menor).
- **distroless/static:nonroot**: sem shell, sem gerenciador de pacotes, roda como usuário sem
  privilégios. Menor superfície de ataque. (Consequência: não dá para `docker exec ... sh` na API.)
- `.dockerignore` exclui `.git`, `.env`, `bin/` e `*.md` do contexto de build.

### 12.2 `docker-compose.yml`

```mermaid
flowchart LR
    db["db<br/>postgres:17-alpine<br/>porta 5432<br/>healthcheck pg_isready"] -- "service_healthy" --> migrate["migrate<br/>migrate/migrate:v4.18.3<br/>roda e sai"]
    migrate -- "service_completed_successfully" --> api["api<br/>build: Dockerfile<br/>porta 8080"]
    db --- vol[("volume pgdata")]
```

| Container | Imagem | Papel | Portas | Ciclo de vida |
|---|---|---|---|---|
| **db** | `postgres:17-alpine` | banco de dados. Dados no volume `pgdata` (sobrevivem a `down`; apagados com `down -v`). *Healthcheck* `pg_isready` a cada 3 s | `${POSTGRES_PORT:-5432}:5432` | contínuo |
| **migrate** | `migrate/migrate:v4.18.3` | aplica as migrações pendentes (`up`) e **termina**. Monta `./migrations` como somente leitura. Só começa quando o `db` está saudável | — | executa e sai (código 0) |
| **api** | construída pelo `Dockerfile` | a aplicação. Só começa quando o `migrate` termina **com sucesso** — a API nunca roda com o banco desatualizado | `${API_PORT:-8080}:8080` | contínuo |

Os containers se enxergam pelo **nome do serviço** numa rede interna criada pelo Compose: a API
conecta em `db:5432`, não em `localhost`. As portas publicadas (`5432`, `8080`) são para acesso a
partir da sua máquina.

Comandos úteis:

```bash
docker compose ps                   # estado dos containers (migrate aparece como "exited (0)")
docker compose logs -f api          # logs da API em tempo real
docker compose logs migrate         # ver quais migrações foram aplicadas
docker compose exec db psql -U findplayers -d findplayers    # console SQL
docker compose up -d --build api    # recompila e reinicia só a API
docker compose down                 # para (mantém dados)
docker compose down -v              # para e apaga o banco
```

Consultas úteis no `psql`:

```sql
\dt                                              -- tabelas
\d events                                        -- estrutura de uma tabela
SELECT version, dirty FROM schema_migrations;    -- versão das migrações
SELECT name, email, category, deleted_at FROM users ORDER BY created_at DESC LIMIT 5;
```

---

## 13. Variáveis de ambiente

O Compose lê o arquivo `.env` (se existir) para substituir `${VAR:-padrão}` no
`docker-compose.yml`. Modelo: `.env.example`. O `.env` está no `.gitignore` — segredos não vão
para o repositório.

### 13.1 Lidas pela API (`internal/config/config.go`)

| Variável | Padrão | Obrigatória | Descrição |
|---|---|---|---|
| `HTTP_ADDR` | `:8080` | não | endereço em que a API escuta |
| `DATABASE_URL` | — (o Compose monta a partir das `POSTGRES_*`) | **sim** | URL de conexão do Postgres |
| `JWT_SECRET` | — (nem o Compose tem padrão: defina no `.env`) | **sim** | chave de assinatura dos tokens; **mínimo 32 caracteres**. Gere com `openssl rand -hex 32`. Trocar a chave invalida todos os tokens |
| `JWT_TTL` | `168h` | não | validade do token (formato Go: `24h`, `30m`) |
| `PUSH_DRIVER` | `expo` | não | `expo` envia de verdade; `log` só registra no log |
| `EXPO_PUSH_URL` | API pública do Expo | não | endereço da API do Expo (alterado só em testes) |
| `EXPO_ACCESS_TOKEN` | vazio | não | necessário só se o projeto Expo ativar *enhanced push security* |
| `APP_TIMEZONE` | `America/Sao_Paulo` | não | fuso usado para escrever datas nas notificações |
| `MAIL_DRIVER` | `smtp` | não | `smtp` envia emails; `log` só registra no log (o `.env.example` usa `log`) |
| `SMTP_HOST` | — | com `smtp` | servidor de email (ex.: `smtp-relay.brevo.com`) |
| `SMTP_PORT` | `587` | não | `587` = STARTTLS; `465` = TLS direto |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | vazio | não | credenciais; a senha só é enviada com TLS |
| `SMTP_FROM` | — | com `smtp` | remetente, ex.: `Find Players <nao-responda@seudominio.com>` |
| `AUTH_ATTEMPT_LIMIT` | `20` | não | tentativas que falharam por IP a cada 15 min (login, recuperação); `0` desativa |
| `TRUST_PROXY` | `false` | não | `true` só atrás de proxy reverso: IP do cliente vem de `X-Forwarded-For` |

A API **recusa iniciar** se `DATABASE_URL` ou `JWT_SECRET` faltarem, se o segredo for curto, se
`MAIL_DRIVER=smtp` sem `SMTP_HOST`/`SMTP_FROM`, ou se alguma variável tiver valor inválido —
melhor falhar na subida do que em produção. `config.Load` tem testes para cada caso (100% de cobertura).

### 13.2 Lidas pelo Docker Compose

| Variável | Padrão | Descrição |
|---|---|---|
| `POSTGRES_USER` / `POSTGRES_PASSWORD` / `POSTGRES_DB` | `findplayers` | credenciais e nome do banco (usadas pelo `db`, `migrate` e para montar a `DATABASE_URL` da `api`) |
| `POSTGRES_PORT` | `5432` | porta do banco na sua máquina |
| `API_PORT` | `8080` | porta da API na sua máquina |
| `COMPOSE_PROJECT_NAME` | nome da pasta | permite subir uma segunda stack isolada (usado no `docs/CI.md`) |

### 13.3 Lidas pelos testes

| Variável | Descrição |
|---|---|
| `TEST_DATABASE_URL` | se definida, habilita os testes de integração e de contrato contra esse banco |

---

## 14. Testes

```mermaid
flowchart TB
    E2E["smoke.sh — 100 verificações<br/>stack Docker completa, via HTTP"]
    CT["Teste de contrato OpenAPI<br/>todas as rotas, banco real, respostas validadas pela especificação"]
    INT["Integração dos repositórios<br/>Postgres real: SQL, concorrência, anonimização"]
    UNIT["Unitários<br/>domínio, casos de uso (dublês), handlers HTTP (dublês), JWT, Expo, Hub"]
    E2E --- CT --- INT --- UNIT
```

| Tipo | Onde | Precisa de | O que garante |
|---|---|---|---|
| Domínio | `internal/domain/*_test.go` | nada | regras de elegibilidade, misto, categorias, prazos, fila, edição |
| Casos de uso | `internal/app/*_test.go` | nada (repositórios falsos em memória) | orquestração, mudanças publicadas, quem recebe cada push, exclusão de conta |
| Handlers HTTP | `internal/adapters/http/handlers_test.go` | nada (casos de uso falsos) | tradução HTTP ↔ casos de uso: token, parâmetros, status, erros |
| WebSocket | `internal/adapters/http/realtime_test.go` | nada (servidor de teste) | assinatura, filtragem, autenticação, desligamento |
| Rotas × especificação | `internal/adapters/http/openapi_test.go` | nada | toda rota do router está documentada e vice-versa |
| JWT, Expo, fila | `security/`, `push/`, `dispatch/` | nada (servidor HTTP falso para o Expo) | algoritmo, expiração, lotes, tokens inválidos, entrega e esvaziamento |
| Email | `internal/adapters/mail/smtp_test.go` | nada (servidor SMTP falso dentro do teste) | envelope, assunto e corpo UTF-8, injeção de cabeçalho, erro de conexão |
| Limite de tentativas | `internal/adapters/http/ratelimit_test.go` | nada (relógio controlado) | só falhas contam, bloqueio, recuperação com o tempo, IP via proxy |
| Configuração | `internal/config/config_test.go` | nada | padrões, sobrescritas e cada valor inválido |
| Integração | `internal/adapters/postgres/*_test.go` | `TEST_DATABASE_URL` | SQL real, **inscrições concorrentes na última vaga**, ordem da fila, anonimização, busca sem acento e com `%`/`_`, elegíveis, **tentativas de código em paralelo** |
| Contrato | `internal/server/contract_test.go` | `TEST_DATABASE_URL` | cada resposta de cada rota (sucesso e erro) bate com `api/openapi.yaml`: status, campos obrigatórios, tipos, enums, nenhum campo não documentado |
| Ponta a ponta | `scripts/smoke.sh` | stack no ar | o sistema empacotado (imagem Docker) funciona de fora para dentro |

A separação em portas é o que permite os três primeiros tipos rodarem em milissegundos, sem
banco. No CI, os testes rodam com `-race` (detector de acesso concorrente sem sincronização) e o
`govulncheck` procura vulnerabilidades conhecidas no Go e nas dependências. Comandos: `README.md` (seção 4) e `docs/CI.md`.

---

## 15. Ferramentas de apoio

| Ferramenta | Uso |
|---|---|
| `scripts/smoke.sh [URL]` | regressão de todas as rotas; sai com código 1 se algo falhar |
| `go run ./cmd/wscat -token <jwt> [-events id1,id2] [-for 30s]` | mostra as mudanças em tempo real (demonstração do WebSocket) |
| `Makefile` | atalhos (`make up`, `make test-integration`...), se o `make` estiver instalado |
| http://localhost:8080/docs | Swagger UI: explorar e testar a API |
| `postman/` | coleção do Postman (`docs/POSTMAN.md`) |
| `.github/workflows/ci.yml` | CI a cada push (`docs/CI.md`) |

---

## 16. Decisões de projeto e limitações

### 16.1 Decisões

| Decisão | Motivo |
|---|---|
| Sem framework web (`net/http` puro) | o roteador da biblioteca padrão já suporta métodos e parâmetros; menos dependências |
| Sem ORM (SQL escrito à mão com `pgx`) | consultas com agregação (`FILTER`, `array_agg`) e travas (`FOR UPDATE`) ficam explícitas |
| Contadores calculados na consulta, não armazenados | impossível ficarem dessincronizados |
| Regras de concorrência por trava de linha + `EventState` | regras no domínio, testáveis; concorrência resolvida pelo banco |
| Cancelamento e exclusão de conta sem apagar registros | histórico preservado; LGPD atendida por anonimização |
| Notificações assíncronas | falha ou lentidão do Expo não afeta a API |
| Valores de domínio em português (`masculino`, `misto`) | alinhados ao app; o frontend não precisa traduzir |
| Contrato OpenAPI verificado por teste | a documentação não pode ficar desatualizada |
| Locais numa lista fechada (tabela + migração), sem texto livre nem mapa | garante lugares conhecidos e seguros; sem depender de serviço pago (Google Maps); o `id` estável funciona como enum para o app, mas a lista pode crescer sem mudar código |

### 16.2 Limitações (trabalhos futuros)

- **Fila de notificações em memória**: mudanças pendentes se perdem se o processo cair. Evolução:
  tabela *outbox* no Postgres ou fila externa.
- **Uma instância**: o WebSocket e a fila vivem no processo; com várias instâncias seria preciso um
  barramento (Postgres `LISTEN/NOTIFY`, Redis).
- Recibos de entrega do Expo não são consultados.
- Não há refresh token; limite de tentativas em memória (seção [7.7](#77-limitações-conhecidas)).
- Quem está na fila e deixa de ser elegível após uma edição permanece na fila, mas nunca é promovido.
- Sem preferências de notificação por usuário.

---

## 17. Glossário

| Termo | Significado |
|---|---|
| **Adaptador** | código que liga uma porta a uma tecnologia concreta (HTTP, Postgres, Expo) |
| **Bcrypt** | algoritmo de hash de senhas, lento de propósito, com *salt* |
| **Composition root** | o único lugar que cria e conecta as implementações concretas (`internal/server`) |
| **Contexto (`context.Context`)** | objeto do Go que carrega prazo, cancelamento e valores (ex.: ID do usuário) ao longo de uma requisição |
| **Distroless** | imagem Docker sem sistema operacional completo, só o necessário para rodar o binário |
| **Dublê de teste (fake/stub)** | implementação falsa de uma interface usada em testes |
| **Goroutine** | tarefa concorrente leve do Go |
| **Idempotente** | repetir a operação produz o mesmo resultado (ex.: registrar o mesmo token de push) |
| **JWT** | token assinado com dados do usuário (*JSON Web Token*) |
| **Migração** | script SQL versionado que evolui o esquema do banco |
| **OpenAPI** | formato padrão para descrever APIs HTTP |
| **Porta** | interface que define como o núcleo conversa com o exterior |
| **Pool de conexões** | conjunto de conexões com o banco reaproveitadas entre requisições |
| **`SELECT ... FOR UPDATE`** | consulta que trava as linhas lidas até o fim da transação |
| **Stateless** | o servidor não guarda sessão; cada requisição traz sua autenticação |
| **Transação** | grupo de operações no banco que acontece por inteiro ou não acontece (`BEGIN`/`COMMIT`/`ROLLBACK`) |
| **Upsert** | inserir ou, se já existir, atualizar (`INSERT ... ON CONFLICT DO UPDATE`) |
| **WebSocket** | conexão persistente e bidirecional entre cliente e servidor |

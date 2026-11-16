# Find Players — Backend

[![CI](https://github.com/ludico1959/find-players/actions/workflows/ci.yml/badge.svg)](https://github.com/ludico1959/find-players/actions/workflows/ci.yml)

Trabalho de Conclusão de Curso (TCC) — IFRS / TADS.

API em Go para organização de partidas de beach tennis. Arquitetura Ports and Adapters.

## Instalação e teste local

### 1. Pré-requisitos

| Ferramenta | Para quê | Obrigatório |
|---|---|---|
| [Git](https://git-scm.com/) | clonar o repositório | sim |
| [Docker](https://docs.docker.com/get-docker/) com Docker Compose v2 (`docker compose version`) | rodar banco, migrações e API | sim |
| `curl` e [`jq`](https://jqlang.org/) | testar pelo terminal e rodar o `scripts/smoke.sh` | recomendado |
| [Go 1.27+](https://go.dev/dl/) | rodar os testes automatizados e o `cmd/wscat` | só para os testes |

Não é preciso instalar o PostgreSQL nem o Go para só rodar a API: tudo sobe em containers.

> **Linux:** se o Docker exigir `sudo`, adicione seu usuário ao grupo `docker`
> (`sudo usermod -aG docker $USER`) e abra uma nova sessão.

### 2. Clonar e subir

```bash
git clone https://github.com/ludico1959/find-players.git
cd find-players
cp .env.example .env               # opcional: os valores padrão já funcionam
docker compose up -d --build       # Postgres + migrações + API
```

A primeira execução baixa as imagens e compila a API (alguns minutos). Para confirmar:

```bash
curl localhost:8080/health
# {"database":"up","status":"ok"}
```

> Sem um `.env`, a API usa um `JWT_SECRET` de desenvolvimento e `PUSH_DRIVER=expo`.
> Para testar sem enviar notificações de verdade, suba com `PUSH_DRIVER=log docker compose up -d --build`
> e veja as notificações em `docker compose logs -f api`.

### 3. Explorar a API

**Pelo navegador:** abra http://localhost:8080/docs (Swagger UI). Cadastre-se em `POST /auth/register`,
copie o `token` da resposta, clique em **Authorize** e cole o token. As demais rotas podem ser
testadas pelo botão **Try it out**.

**Pelo terminal:**

```bash
# Cadastro (guarda o token)
TOKEN=$(curl -s localhost:8080/auth/register -H 'Content-Type: application/json' \
  -d '{"name":"Ana","email":"ana@example.com","password":"senhaforte","gender":"feminino","category":"C"}' \
  | jq -r .token)

# Cria um evento daqui a 3 dias, já inscrevendo a criadora
curl -s localhost:8080/events -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d "{\"starts_at\":\"$(date -u -d '+3 days' +%Y-%m-%dT19:00:00Z)\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":4,\"location\":\"Arena\",\"join\":true}" | jq

# Calendário (próximos 31 dias)
curl -s localhost:8080/events -H "Authorization: Bearer $TOKEN" | jq '.events[] | {id, starts_at, spots_left}'
```

(No macOS, troque `date -u -d '+3 days'` por `date -u -v+3d`.)

**Tempo real (WebSocket):** com o Go instalado, em outro terminal,

```bash
go run ./cmd/wscat -token "$TOKEN"
```

mostra as mudanças dos eventos (inscrições, cancelamentos, lista de espera) à medida que acontecem.

### 4. Rodar os testes

Com a stack no ar (passo 2):

```bash
# Regressão de ponta a ponta: percorre todas as rotas (requer curl e jq)
scripts/smoke.sh                   # → "Resultado: 76 ok, 0 falha(s)"

# Testes unitários (não precisam de banco)
go test ./...

# Unitários + integração com o Postgres + contrato OpenAPI
TEST_DATABASE_URL="postgres://findplayers:findplayers@localhost:5432/findplayers?sslmode=disable" \
  go test -count=1 ./...
```

Os testes de integração e de contrato são pulados quando `TEST_DATABASE_URL` não está definida.
Os mesmos passos rodam no CI a cada push (`.github/workflows/ci.yml`).

### 5. Parar e limpar

```bash
docker compose logs -f api         # acompanhar os logs
docker compose down                # para os containers (mantém os dados)
docker compose down -v             # para e apaga o banco
```

### Problemas comuns

| Sintoma | Solução |
|---|---|
| `port is already allocated` (8080 ou 5432) | outro serviço usa a porta: defina `API_PORT` / `POSTGRES_PORT` no `.env` (ajuste a URL dos testes se mudar a do banco) |
| `permission denied` ao usar o Docker | veja a nota sobre o grupo `docker` no passo 1 |
| O app no celular não acessa `localhost:8080` | no aparelho, `localhost` é o próprio celular: use o IP do computador na rede (ex.: `http://192.168.0.10:8080`); no emulador Android, `http://10.0.2.2:8080` |
| `/docs` abre em branco | o Swagger UI é carregado da CDN jsDelivr: precisa de internet no navegador |

O `Makefile` tem atalhos para os mesmos comandos (`make up`, `make down`, `make logs`, `make test`,
`make test-integration`, `make run-local`), caso o `make` esteja instalado.

## Estrutura

```
api/                  especificação OpenAPI (openapi.yaml), embutida no binário
cmd/api/              ponto de entrada (config, banco, servidor HTTP, desligamento)
cmd/wscat/            cliente WebSocket de linha de comando (testes/demonstração)
internal/
  server/             composition root (monta adapters e casos de uso) + teste de contrato
  config/             leitura de variáveis de ambiente
  domain/             entidades e regras de negócio (sem dependências externas)
  ports/              portas: entrada (usecases.go: casos de uso) e saída (ports.go: banco, push, senhas, tokens)
  app/                casos de uso (implementam as portas de entrada, usam só as de saída)
  adapters/
    http/             handlers, rotas, middlewares, WebSocket, Swagger UI
    postgres/         implementação dos repositórios
    push/             envio de notificações (Expo ou log)
    security/         bcrypt e JWT
    dispatch/         processamento assíncrono das mudanças (push e WebSocket)
migrations/           migrações SQL (golang-migrate)
scripts/smoke.sh      teste de regressão de todas as rotas
docs/ROADMAP.md       fases, regras de negócio e decisões
```

## Arquitetura (Ports and Adapters)

```
  ENTRADA                         NÚCLEO                              SAÍDA

  http (REST, Swagger) ─┐                                    ┌─▶ postgres  (repositórios)
                        ├─▶ ports/usecases.go                ├─▶ push      (Expo ou log)
  http/Hub (WebSocket) ─┘        ▲ implementa                ├─▶ security  (bcrypt, JWT)
                                 │                           └─▶ dispatch  (mudanças async → push, Hub)
                               app ──▶ ports/ports.go ◀── implementam ──┘
                                 │
                                 ▼
                               domain (entidades e regras, sem dependências)

  server/: composition root, único pacote que conhece todos e faz a montagem
```

- `domain` não importa nada; `app` importa só `domain` e `ports`; adaptadores não importam uns aos outros.
- Adaptadores de entrada dependem das interfaces de `ports/usecases.go`, nunca de `app` — por isso os
  handlers são testados com dublês (`internal/adapters/http/handlers_test.go`).
- Detalhes de fornecedores ficam nos adaptadores (ex.: o formato do token do Expo é validado por
  `push`, através da porta `PushSender.ValidToken`).
- Cada adaptador declara, em `ports.go`, as portas que implementa (verificado na compilação).

## Rotas

| Método | Rota | Auth | Descrição |
|--------|------|------|-----------|
| GET | `/health` | — | status da API e do banco |
| GET | `/docs` | — | Swagger UI |
| GET | `/openapi.yaml` | — | especificação OpenAPI |
| POST | `/auth/register` | — | cadastro (`name`, `email`, `password`, `gender`, `category`) → `{token, user}` |
| POST | `/auth/login` | — | login (`email`, `password`) → `{token, user}` |
| GET | `/me` | Bearer | dados do usuário autenticado |
| PATCH | `/me` | Bearer | edita nome, gênero, categoria |
| PUT | `/me/password` | Bearer | troca a senha |
| DELETE | `/me` | Bearer | exclui a conta (anonimização) |
| GET | `/events` | Bearer | calendário (`from`, `to`, `category`, `gender`) |
| POST | `/events` | Bearer | cria evento (`join: true` inscreve o criador) |
| GET | `/events/{id}` | Bearer | detalhes + inscritos |
| PUT | `/events/{id}` | Bearer | edita (só criador) |
| DELETE | `/events/{id}` | Bearer | cancela (só criador; corpo opcional `{reason}`) |
| POST | `/events/{id}/registrations` | Bearer | inscrever-se |
| DELETE | `/events/{id}/registrations/me` | Bearer | sair do evento |
| DELETE | `/events/{id}/registrations/{userId}` | Bearer | organizador remove um jogador |
| POST | `/events/{id}/waitlist` | Bearer | entrar na lista de espera |
| DELETE | `/events/{id}/waitlist/me` | Bearer | sair da lista de espera |
| GET | `/me/events` | Bearer | eventos criados, inscritos e em lista de espera |
| GET | `/ws` | Bearer ou `?token=` | WebSocket: mudanças de eventos em tempo real (protocolo em docs/ROADMAP.md) |
| PUT | `/me/push-tokens` | Bearer | registra token Expo do aparelho |
| DELETE | `/me/push-tokens` | Bearer | remove token (logout) |

Plano e status das fases: [docs/ROADMAP.md](docs/ROADMAP.md).

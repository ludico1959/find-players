# Find Players

[![CI](https://github.com/ludico1959/find-players/actions/workflows/ci.yml/badge.svg)](https://github.com/ludico1959/find-players/actions/workflows/ci.yml)

Trabalho de Conclusão de Curso (TCC) — IFRS Campus Rio Grande / TADS.

Aplicativo para organizar partidas de beach tennis em Rio Grande/RS: calendário de jogos,
inscrição de acordo com a categoria e o gênero do jogador, lista de espera com promoção
automática e atualização das telas em tempo real.

O repositório reúne as duas partes do sistema:

| Parte | Onde | Tecnologias |
|---|---|---|
| API | raiz do repositório | Go, PostgreSQL, Docker, arquitetura Ports and Adapters |
| Aplicativo | [`mobile/`](mobile/README.md) | React Native + Expo |

A especificação OpenAPI (`api/openapi.yaml`), que define o contrato entre as duas, fica em um só
lugar e gera tanto a documentação interativa da API quanto os tipos de dados do aplicativo.

## Instalação e teste local

### 1. Pré-requisitos

| Ferramenta | Para quê | Obrigatório |
|---|---|---|
| [Git](https://git-scm.com/) | clonar o repositório | sim |
| [Docker](https://docs.docker.com/get-docker/) com Docker Compose v2 (`docker compose version`) | rodar banco, migrações e API | sim |
| `curl` e [`jq`](https://jqlang.org/) | testar pelo terminal e rodar o `scripts/smoke.sh` | recomendado |
| [Go 1.27.4+](https://go.dev/dl/) | rodar os testes automatizados e o `cmd/wscat` | só para os testes |

Não é preciso instalar o PostgreSQL nem o Go para só rodar a API: tudo sobe em containers.

> **Linux:** se o Docker exigir `sudo`, adicione seu usuário ao grupo `docker`
> (`sudo usermod -aG docker $USER`) e abra uma nova sessão.

### 2. Clonar e subir

```bash
git clone https://github.com/ludico1959/find-players.git
cd find-players
cp .env.example .env               # configuração local (o .env não vai para o Git)
# Gera o segredo dos tokens (obrigatório; sem ele a API não sobe):
sed -i "s/^JWT_SECRET=$/JWT_SECRET=$(openssl rand -hex 32)/" .env
docker compose up -d --build       # Postgres + migrações + API
```

(No macOS, use `sed -i ''` no lugar de `sed -i`; ou abra o `.env` e cole o resultado de
`openssl rand -hex 32` depois de `JWT_SECRET=`.)

A primeira execução baixa as imagens e compila a API (alguns minutos). Para confirmar:

```bash
curl localhost:8080/health
# {"database":"up","status":"ok"}
```

> O `.env.example` vem com `MAIL_DRIVER=log`: os emails de recuperação de senha **não são enviados**,
> aparecem em `docker compose logs -f api` (com o código). Com `PUSH_DRIVER=expo` as notificações são
> enviadas de verdade; para só vê-las no log, troque para `PUSH_DRIVER=log` no `.env`.
>
> **Push e o app:** o app atual não registra aparelhos para push (`PUT /me/push-tokens`); ele avisa
> o usuário **dentro do app**, pelo WebSocket. O envio de push continua implementado na API para
> uma integração futura (ver `docs/PLANO_TCC.md`).
> Para produção, veja [Variáveis de ambiente](#variáveis-de-ambiente).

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

# Locais onde é possível marcar jogos (o evento usa o "id" de um deles)
curl -s localhost:8080/venues -H "Authorization: Bearer $TOKEN" | jq '.venues[] | {id, name}'

# Cria um evento daqui a 3 dias, já inscrevendo a criadora
curl -s localhost:8080/events -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d "{\"starts_at\":\"$(date -u -d '+3 days' +%Y-%m-%dT19:00:00Z)\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":4,\"venue_id\":\"m9-arena-do-mestre\",\"join\":true}" | jq

# Calendário (próximos 31 dias)
curl -s localhost:8080/events -H "Authorization: Bearer $TOKEN" | jq '.events[] | {id, starts_at, spots_left}'
```

(No macOS, troque `date -u -d '+3 days'` por `date -u -v+3d`.)

**Dados de demonstração:** `scripts/seed.sh` cadastra, pela própria API, 6 jogadores e 5 jogos nos
próximos dias (um deles lotado e com lista de espera). A senha de todos é `demo1234`.

```bash
scripts/seed.sh                    # ou: scripts/seed.sh http://localhost:PORTA
```

**Pelo Postman:** importe os arquivos da pasta `postman/` (coleção com 43 requisições e testes
automáticos de cada resposta). O passo a passo está em [`docs/POSTMAN.md`](docs/POSTMAN.md).

**Tempo real (WebSocket):** com o Go instalado, em outro terminal,

```bash
go run ./cmd/wscat -token "$TOKEN"
```

mostra as mudanças dos eventos (inscrições, cancelamentos, lista de espera) à medida que acontecem.

### 4. Rodar os testes

Com a stack no ar (passo 2):

```bash
# Regressão de ponta a ponta: percorre todas as rotas (requer curl e jq)
scripts/smoke.sh                   # → "Resultado: 100 ok, 0 falha(s)"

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

### Locais pré-cadastrados

O evento não aceita endereço em texto livre: o organizador escolhe um local da lista
(`GET /venues`), o que garante que o jogo acontece num lugar conhecido. A lista traz
as arenas de Rio Grande/RS (migração `000008_locais_rio_grande`); os **locais de exemplo** da migração 7
(ids `exemplo-...`) ficam desativados.

Para cadastrar outros locais, crie uma migração nova (ex.: `migrations/000009_novos_locais.up.sql`):

```sql
INSERT INTO venues (id, name, address, neighborhood, city) VALUES
  ('arena-do-joao', 'Arena do João', 'Rua das Flores, 123', 'Centro', 'Rio Grande');
```

e o `.down.sql` correspondente (`DELETE FROM venues WHERE id = 'arena-do-joao';`).
O `id` usa letras minúsculas, números e hífens e **não deve mudar** depois de criado (o app o
guarda). Para tirar um local da lista, desative-o (`active = false`) em vez de apagar: os eventos
antigos continuam nele, mas nenhum evento novo pode ser marcado ali.

### Problemas comuns

| Sintoma | Solução |
|---|---|
| `port is already allocated` (8080 ou 5432) | outro serviço usa a porta: defina `API_PORT` / `POSTGRES_PORT` no `.env` (ajuste a URL dos testes se mudar a do banco) |
| `permission denied` ao usar o Docker | veja a nota sobre o grupo `docker` no passo 1 |
| O app no celular não acessa `localhost:8080` | no aparelho, `localhost` é o próprio celular: use o IP do computador na rede (ex.: `http://192.168.0.10:8080`); no emulador Android, `http://10.0.2.2:8080` |
| `/docs` abre em branco | o Swagger UI é carregado da CDN jsDelivr: precisa de internet no navegador |
| `required variable JWT_SECRET is missing a value` | falta o `.env` ou o `JWT_SECRET` nele: veja o passo 2 |
| API não sobe: `SMTP_HOST e SMTP_FROM são obrigatórios` | defina `MAIL_DRIVER=log` no `.env` (desenvolvimento) ou os dados do servidor SMTP |
| `429 too_many_attempts` no login | muitas senhas erradas a partir do mesmo IP (padrão: 20 a cada 15 min). Espere, reinicie a API (`docker compose restart api`) ou use `AUTH_ATTEMPT_LIMIT=0` em desenvolvimento |

O `Makefile` tem atalhos para os mesmos comandos (`make up`, `make down`, `make logs`, `make test`,
`make test-integration`, `make run-local`), caso o `make` esteja instalado.

## Variáveis de ambiente

Definidas no `.env` (modelo em `.env.example`) e repassadas à API pelo `docker-compose.yml`.

| Variável | Padrão | Descrição |
|---|---|---|
| `JWT_SECRET` | — (**obrigatória**) | segredo que assina os tokens; mínimo 32 caracteres (`openssl rand -hex 32`). Quem o conhece consegue se passar por qualquer usuário |
| `JWT_TTL` | `168h` | validade do token (7 dias) |
| `PUSH_DRIVER` | `expo` | `expo` envia notificações; `log` só registra no log |
| `EXPO_ACCESS_TOKEN` | vazio | só se o projeto Expo exigir ("enhanced push security") |
| `MAIL_DRIVER` | `smtp` | `smtp` envia emails; `log` só registra no log (o `.env.example` usa `log`) |
| `SMTP_HOST`, `SMTP_PORT` | —, `587` | servidor de email; porta `587` usa STARTTLS e `465` usa TLS direto |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | vazio | credenciais do servidor (a senha só é enviada com TLS) |
| `SMTP_FROM` | — | remetente, ex.: `Find Players <nao-responda@seudominio.com>` |
| `AUTH_ATTEMPT_LIMIT` | `20` | tentativas **que falharam** (login, código de recuperação) por IP a cada 15 min; `0` desativa |
| `TRUST_PROXY` | `false` | `true` só atrás de um proxy reverso (Caddy, Nginx): o IP do cliente vem de `X-Forwarded-For` |
| `CORS_ALLOWED_ORIGINS` | vazio (desativado) | origens de navegador liberadas, separadas por vírgula, ex.: `http://localhost:8081` para testar o app com Expo Web. O app no celular/emulador não precisa |
| `APP_TIMEZONE` | `America/Sao_Paulo` | fuso das datas nas notificações e emails |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `findplayers` | credenciais do banco |
| `API_PORT`, `POSTGRES_PORT` | `8080`, `5432` | portas expostas no computador |

**Email em produção:** qualquer provedor SMTP serve (ex.: Brevo e Resend têm plano gratuito; Gmail
funciona com "senha de app"). O domínio do `SMTP_FROM` deve estar verificado no provedor (SPF/DKIM),
senão os emails tendem a cair no spam.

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
    mail/             envio de email (SMTP ou log)
    security/         bcrypt e JWT
    dispatch/         processamento assíncrono das mudanças (push e WebSocket)
migrations/           migrações SQL (golang-migrate)
scripts/smoke.sh      teste de regressão de todas as rotas
scripts/seed.sh       dados de demonstração (jogadores e jogos)
postman/              coleção e environment do Postman
docs/                 documentação (ver a seção Documentação)
mobile/               aplicativo React Native + Expo (ver mobile/README.md)
```

## Documentação

| Documento | Conteúdo |
|---|---|
| [`docs/ARQUITETURA.md`](docs/ARQUITETURA.md) | como a API funciona por dentro: camadas, banco de dados, autenticação, tempo real, containers e testes |
| [`docs/ROADMAP.md`](docs/ROADMAP.md) | fases do projeto, regras de negócio e decisões |
| [`docs/PLANO_TCC.md`](docs/PLANO_TCC.md) | plano e situação do TCC |
| [`docs/CI.md`](docs/CI.md) | o processo de integração contínua no GitHub Actions |
| [`docs/POSTMAN.md`](docs/POSTMAN.md) | testes manuais com a coleção do Postman |
| [`mobile/README.md`](mobile/README.md) | instalação e execução do aplicativo |
| `api/openapi.yaml` ou http://localhost:8080/docs | contrato da API: rotas, campos, erros e regras |

## Arquitetura (Ports and Adapters)

```
  ENTRADA                         NÚCLEO                              SAÍDA

  http (REST, Swagger) ─┐                                    ┌─▶ postgres  (repositórios)
                        ├─▶ ports/usecases.go                ├─▶ push      (Expo ou log)
                        │                                    ├─▶ mail      (SMTP ou log)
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
| POST | `/auth/password/forgot` | — | esqueci a senha (`email`): envia código de 6 dígitos por email |
| POST | `/auth/password/reset` | — | redefine (`email`, `code`, `new_password`) → `{token, user}` |
| GET | `/me` | Bearer | dados do usuário autenticado |
| PATCH | `/me` | Bearer | edita nome, gênero, categoria |
| PUT | `/me/password` | Bearer | troca a senha → `{token}` novo (os outros aparelhos saem da conta) |
| DELETE | `/me` | Bearer | exclui a conta (anonimização) |
| GET | `/venues` | Bearer | locais pré-cadastrados (lista fechada) onde é possível marcar jogos |
| GET | `/events` | Bearer | calendário (`from`, `to`, `category`, `gender`, `venue_id`, `eligible=true`, `q=` busca no local/descrição) |
| POST | `/events` | Bearer | cria evento no local `venue_id` (`join: true` inscreve o criador) |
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

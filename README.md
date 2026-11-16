# Find Players — Backend

[![CI](https://github.com/ludico1959/find-players/actions/workflows/ci.yml/badge.svg)](https://github.com/ludico1959/find-players/actions/workflows/ci.yml)

Trabalho de Conclusão de Curso (TCC) — IFRS / TADS.

API em Go para organização de partidas de beach tennis. Arquitetura Ports and Adapters.

## Estrutura

```
api/                  especificação OpenAPI (openapi.yaml), embutida no binário
cmd/api/              ponto de entrada (config, banco, servidor HTTP, desligamento)
cmd/wscat/            cliente WebSocket de linha de comando (testes/demonstração)
internal/
  server/             composition root (monta adapters e casos de uso) + teste de contrato
  config/             leitura de variáveis de ambiente
  domain/             entidades e regras de negócio (sem dependências externas)
  ports/              interfaces (repositórios, serviços externos)
  app/                casos de uso
  adapters/
    http/             handlers, rotas, middlewares
    postgres/         implementação dos repositórios
migrations/           migrações SQL (golang-migrate)
```

## Rodando

```bash
cp .env.example .env     # opcional, os valores padrão já funcionam
make up                  # sobe Postgres, aplica migrações e sobe a API
curl localhost:8080/health
```

Documentação interativa (Swagger UI): http://localhost:8080/docs — especificação em `api/openapi.yaml`.

CI (GitHub Actions, `.github/workflows/ci.yml`): gofmt, vet, `go mod tidy`, migrações up/down/up, testes
unitários + integração + contrato OpenAPI com Postgres, e a stack completa no Docker Compose com o `smoke.sh`.

Teste de regressão de todas as rotas (com a API no ar): `scripts/smoke.sh` (requer `curl` e `jq`).

Outros comandos: `make down`, `make logs`, `make test`, `make migrate-down`,
`make run-local` (API fora do Docker, banco no Docker).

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
| GET | `/me/events` | Bearer | eventos criados e inscritos |
| GET | `/ws` | Bearer ou `?token=` | WebSocket: mudanças de eventos em tempo real (protocolo em docs/ROADMAP.md) |
| PUT | `/me/push-tokens` | Bearer | registra token Expo do aparelho |
| DELETE | `/me/push-tokens` | Bearer | remove token (logout) |

Plano e status das fases: [docs/ROADMAP.md](docs/ROADMAP.md).

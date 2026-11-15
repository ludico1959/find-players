# Roadmap do backend — Find Players

## Status

| Fase | Descrição | Status |
|------|-----------|--------|
| 1 | Esqueleto do projeto, docker-compose, Postgres, migrações, `/health` | ✅ Concluída (commit `7d28d85`) |
| 2 | Autenticação: cadastro, login, JWT, middleware | ✅ Concluída |
| 3 | Eventos e inscrições + regras de negócio + testes unitários | ✅ Concluída |
| 4 | Notificações push (Expo Push) | ⏳ Próxima |
| 5 | Documentação da API (OpenAPI/Swagger) | Pendente |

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

## Fase 4 — Push

- Salvar token Expo do dispositivo no usuário
- Port `Notifier` com adapter para a API do Expo
- Notificar criador quando alguém se inscreve/sai; inscritos quando o evento é alterado/cancelado

## Fase 5 — Documentação

- Especificação OpenAPI + Swagger UI servido pela API

## Como rodar

```bash
make up                      # sobe db + migrações + api (ou: docker compose up -d --build)
curl localhost:8080/health
make down
```

Testes: `go test ./...` (unitários) e, com o banco no ar,
`TEST_DATABASE_URL=postgres://findplayers:findplayers@localhost:5432/findplayers?sslmode=disable go test -run Integration ./internal/adapters/postgres/`

Observação: o `make` não está instalado nesta máquina (`sudo apt install make`). O Go está em `/usr/local/go/bin` — adicione ao PATH se `go` não for encontrado.

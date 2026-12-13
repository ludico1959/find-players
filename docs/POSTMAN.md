# Testando a API no Postman

A pasta `postman/` tem dois arquivos:

| Arquivo | O que é |
|---|---|
| `find-players.postman_collection.json` | a **coleção**: 43 requisições organizadas em pastas, com scripts que guardam tokens e IDs e testes que conferem cada resposta |
| `find-players.local.postman_environment.json` | o **environment** "Find Players — local": `base_url = http://localhost:8080` e `password = senhaforte` |

## 1. Preparar

1. Suba a API (veja o `README.md`; é preciso ter o `.env` com o `JWT_SECRET`). Para ver as
   notificações e os emails no log em vez de enviá-los:
   ```bash
   PUSH_DRIVER=log MAIL_DRIVER=log docker compose up -d --build
   curl localhost:8080/health      # {"database":"up","status":"ok"}
   ```
2. No Postman: **Import** (canto superior esquerdo) → arraste os **dois** arquivos da pasta `postman/`.
3. No seletor de environment (canto superior direito), escolha **Find Players — local**.
   (Se esquecer, a coleção usa os mesmos valores como padrão.)

> **Postman na web:** o site não acessa `localhost` diretamente. Use o **Postman Desktop** ou
> instale o *Postman Desktop Agent* quando o site pedir.

## 2. Como a coleção funciona

As requisições contam uma história, e **dependem das anteriores**: os cadastros guardam os tokens,
a criação do evento guarda o `event_id`, e assim por diante. Por isso, execute **em ordem**.

```
01 Cadastra Ana, Bruno e Carla ─▶ tokens em token_ana / token_bruno / token_carla
03 Ana consulta os locais ─▶ venue_id; cria evento com 2 vagas nesse local (e já entra) ─▶ event_id
04 Bruno entra (lotou) → Carla não consegue (409) → Carla entra na fila
   → Bruno desiste → Carla é promovida automaticamente
   → Ana aumenta para 4 vagas → Bruno volta → Ana remove Bruno
05 Carla registra e remove um token de push
06 Ana cancela o evento com motivo
07 Bruno troca a senha (recebe token novo) e exclui a conta → o token dele deixa de valer
08 Carla esquece a senha: pede o código → você copia o código do log → redefine → login
```

Pastas:

| Pasta | Mostra |
|---|---|
| 00 · Saúde | `/health` (sem token) |
| 01 · Autenticação | cadastro, login, erro de senha (401) e de validação (422) |
| 02 · Conta | `GET/PATCH /me`, requisição sem token (401) |
| 03 · Eventos | locais pré-cadastrados (`GET /venues`), criar evento num local da lista, local fora da lista (422), calendário, filtros, "só os que posso jogar" (`eligible`), busca pelo local (`q`), detalhes |
| 04 · Inscrições e lista de espera | evento lotado, fila, promoção automática, edição, permissão (403), remoção |
| 05 · Notificações push | registrar/remover token do aparelho |
| 06 · Cancelamento | cancelar com motivo, cancelar de novo (409) |
| 07 · Senha e exclusão de conta | troca de senha (devolve token novo), exclusão, token invalidado |
| 08 · Recuperação de senha | "esqueci minha senha": código por email, código errado (400), redefinição |

### Onde ficam os valores

- **Variáveis da coleção** (clique na coleção → aba *Variables*): `token_ana`, `event_id` etc.
  São preenchidas pelos scripts; a coluna *Current value* mostra o valor atual.
- **Scripts** (em cada requisição, aba *Scripts*):
  - *Pre-request*: roda **antes** de enviar — gera emails únicos (`ana-<timestamp>@example.com`,
    para poder repetir a coleção sem erro de "email já cadastrado") e calcula a data do evento
    (daqui a 3 dias, 19h de Brasília).
  - *Post-response*: roda **depois** — guarda o token/ID e executa os testes (`pm.test`).
- **Autenticação**: cada requisição usa a aba *Authorization* → *Bearer Token* com a variável do
  usuário correspondente (`{{token_ana}}`, `{{token_bruno}}`...). Para testar outro usuário, troque
  a variável ali.

## 3. Executar

**Uma a uma (para entender):** abra cada requisição em ordem, clique **Send** e veja:
- o corpo da resposta e o status (ex.: `201 Created`);
- a aba **Test Results** da resposta (testes verdes = comportamento esperado).

**Tudo de uma vez:** clique com o botão direito na coleção → **Run collection** → **Run Find
Players API**. O Runner executa as 34 requisições em ordem e mostra quantos testes passaram.
Pode ser executado várias vezes: cada execução cria usuários e um evento novos.

Enquanto executa, deixe um terminal mostrando o que a API faz por trás (notificações, requisições):

```bash
docker compose logs -f api
```

### Recuperação de senha (pasta 08): o único passo manual

O código de 6 dígitos iria por email. Com `MAIL_DRIVER=log` ele aparece no log da API:

```bash
docker compose logs api | grep 'senha é'
# ... "body":"Olá, Carla!\n\nSeu código para redefinir a senha é: 042517\n\n..."
```

1. Rode **Carla pede o código**.
2. Copie os 6 dígitos para a variável de coleção **`reset_code`** (coleção → aba *Variables*) e salve.
3. Rode **Carla redefine a senha** e depois **Login com a senha redefinida**.

No Runner, sem `reset_code` preenchido, essas duas requisições são **puladas** (aparecem como
*skipped*), e o resto da coleção passa normalmente. O código vale 15 minutos e uma única vez.

## 4. Lendo as respostas

- **Sucesso**: `200` (consulta/edição), `201` (criou), `204` (feito, sem corpo).
- **Erro**: sempre no formato
  ```json
  {"error": {"code": "event_full", "message": "evento lotado", "fields": {"campo": "mensagem"}}}
  ```
  `code` é estável (o app usa para decidir a mensagem); `fields` só aparece no 422.

| Status | Significado | Exemplos de `code` |
|---|---|---|
| 400 | JSON malformado / campo desconhecido / parâmetro inválido | `invalid_json`, `invalid_query` |
| 401 | sem token, token inválido ou de conta excluída; login errado | `unauthorized`, `invalid_credentials` |
| 403 | só o organizador pode fazer isso | `forbidden` |
| 404 | evento não existe | `not_found`, `player_not_registered` |
| 409 | regra de negócio | `event_full`, `gender_not_allowed`, `category_not_allowed`, `leave_deadline_passed`, `event_cancelled`... |
| 400 | código de recuperação errado, vencido ou já usado | `invalid_reset_code` |
| 422 | dados inválidos | `validation_error` |
| 429 | muitas tentativas erradas (login/código) do mesmo IP | `too_many_attempts` (veja o cabeçalho `Retry-After`) |

A lista completa de rotas, campos e códigos está em http://localhost:8080/docs.

## 5. Ideias para explorar por conta própria

Duplique uma requisição (botão direito → *Duplicate*) e altere o corpo:

- **Evento misto**: `"gender": "misto", "max_players": 4` — duas vagas por gênero; uma terceira
  mulher recebe `gender_spots_full`.
- **Categoria**: cadastre alguém com `"category": "A"` e tente entrar num evento categoria C →
  `category_not_allowed` (só a própria categoria, uma acima ou uma abaixo).
- **Prazo de 2h**: crie um evento começando em 1h30 (edite o script de pre-request) e tente
  desistir → `leave_deadline_passed`.
- **Edição incompatível**: com uma mulher inscrita, tente mudar o evento para `"gender": "masculino"`
  → `422`.

## 6. Alternativa: gerar a coleção a partir da especificação

O Postman também importa a especificação OpenAPI: **Import** → cole
`http://localhost:8080/openapi.yaml`. Isso gera uma requisição para cada rota, com exemplos — útil
como referência, mas **sem** os scripts que encadeiam o fluxo. A coleção desta pasta é a mais
indicada para testar.

## Problemas comuns

| Sintoma | Causa / solução |
|---|---|
| `Could not send request` / `ECONNREFUSED` | API não está no ar: `docker compose ps` e `curl localhost:8080/health` |
| `401` em tudo | as requisições de cadastro (pasta 01) não foram executadas, ou o token expirou (7 dias): rode a pasta 01 de novo |
| `404` em `/events/{{event_id}}` | a requisição "Criar evento" não foi executada nesta sessão |
| URL aparece como `{{base_url}}/...` em vermelho | variável não resolvida: selecione o environment ou reimporte a coleção |
| Erros 409 inesperados no meio do fluxo | as requisições foram executadas fora de ordem: rode a coleção inteira pelo Runner |
| `429 too_many_attempts` no login | mais de 20 senhas erradas em 15 min a partir do seu computador (cada execução da coleção erra 1–2 de propósito). Espere ou `docker compose restart api` |
| "Carla redefine a senha" aparece como *skipped* | a variável `reset_code` está vazia: veja "Recuperação de senha" acima |

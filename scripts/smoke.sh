#!/usr/bin/env bash
# Teste de regressão de ponta a ponta da API (todas as rotas).
# Uso: scripts/smoke.sh [BASE_URL]   (padrão: http://localhost:8080)
# Requer: curl, jq, date (GNU). Cria usuários com emails aleatórios; não apaga dados.
# A recuperação de senha completa lê o código no log da API (MAIL_DRIVER=log). Para outro jeito
# de ler o log, defina SMOKE_LOGS_CMD (padrão: docker compose logs --no-log-prefix api).
set -uo pipefail

B="${1:-http://localhost:8080}"
R="$RANDOM$RANDOM"
PASS=0
FAIL=0

# req MÉTODO ROTA TOKEN [CORPO] → define $STATUS e $BODY
req() {
  local method=$1 path=$2 token=$3 data=${4:-}
  local args=(-s -X "$method" -w $'\n%{http_code}' "$B$path")
  [[ -n "$token" ]] && args+=(-H "Authorization: Bearer $token")
  [[ -n "$data" ]] && args+=(-H "Content-Type: application/json" -d "$data")
  local out
  out=$(curl "${args[@]}")
  STATUS=${out##*$'\n'}
  BODY=${out%$'\n'*}
}

# check DESCRIÇÃO STATUS_ESPERADO [FILTRO_JQ VALOR_ESPERADO]...
check() {
  local desc=$1 want=$2
  shift 2
  local ok=1 detail=""
  [[ "$STATUS" == "$want" ]] || { ok=0; detail="status $STATUS (esperado $want)"; }
  while (($# >= 2)); do
    local got
    got=$(jq -r "$1" <<<"$BODY" 2>/dev/null)
    [[ "$got" == "$2" ]] || { ok=0; detail+=" | $1 = '$got' (esperado '$2')"; }
    shift 2
  done
  if ((ok)); then
    PASS=$((PASS + 1)); printf '  ✔ %s\n' "$desc"
  else
    FAIL=$((FAIL + 1)); printf '  ✘ %s — %s\n      corpo: %s\n' "$desc" "$detail" "${BODY:0:300}"
  fi
}

register() { # nome gênero categoria → imprime o token
  req POST /auth/register "" "{\"name\":\"$1\",\"email\":\"$1-$R@smoke.test\",\"password\":\"senhaforte\",\"gender\":\"$2\",\"category\":\"$3\"}"
  jq -r .token <<<"$BODY"
}
user_id() { req GET /me "$1"; jq -r .id <<<"$BODY"; }
at() { date -u -d "$1" +%Y-%m-%dT%H:%M:00Z; }

echo "== Saúde"
req GET /health ""
check "GET /health" 200 .status ok .database up
req GET /docs ""
check "GET /docs (Swagger UI)" 200
req GET /openapi.yaml ""
check "GET /openapi.yaml" 200

echo "== Autenticação"
ANA=$(register Ana feminino C)
req POST /auth/register "" "{\"name\":\"Ana\",\"email\":\"ANA-$R@smoke.test\",\"password\":\"senhaforte\",\"gender\":\"feminino\",\"category\":\"C\"}"
check "email duplicado (outra caixa)" 409 .error.code email_taken
req POST /auth/register "" '{"name":"","email":"x","password":"1","gender":"livre","category":"F"}'
check "cadastro inválido lista os campos" 422 '.error.fields | keys | join(",")' "category,email,gender,name,password"
req POST /auth/register "" '{"email":"a@b.com","admin":true}'
check "campo desconhecido" 400 .error.code invalid_json
req POST /auth/login "" "{\"email\":\"ana-$R@smoke.test\",\"password\":\"senhaforte\"}"
check "login" 200 .user.name Ana
req POST /auth/login "" "{\"email\":\"ana-$R@smoke.test\",\"password\":\"errada123\"}"
check "login senha errada" 401 .error.code invalid_credentials
req GET /me ""
check "sem token" 401 .error.code unauthorized
req GET /me "abc.def.ghi"
check "token inválido" 401 .error.code unauthorized
req GET /me "$ANA"
check "GET /me" 200 .gender feminino .category C

echo "== Perfil e senha"
req PATCH /me "$ANA" '{"name":"  Ana Souza ","category":"B"}'
check "PATCH /me" 200 .name "Ana Souza" .category B
req PATCH /me "$ANA" '{"category":"C"}'
check "PATCH /me volta para C" 200 .category C
req PATCH /me "$ANA" '{"gender":"misto"}'
check "PATCH /me gênero inválido" 422 '.error.fields.gender' "valor inválido"
req PUT /me/password "$ANA" '{"current_password":"errada123","new_password":"novasenha1"}'
check "troca de senha: atual errada" 422 '.error.fields.current_password' "senha incorreta"
req PUT /me/password "$ANA" '{"current_password":"senhaforte","new_password":"curta"}'
check "troca de senha: nova curta" 422 '.error.fields.new_password | length > 0' true
sleep 1 # o "iat" do token tem precisão de segundos: garante que o token antigo é de antes da troca
OLD_ANA=$ANA
req PUT /me/password "$ANA" '{"current_password":"senhaforte","new_password":"novasenha1"}'
check "troca de senha devolve token novo" 200 '.token | length > 20' true
ANA=$(jq -r .token <<<"$BODY")
req GET /me "$OLD_ANA"
check "token antigo foi revogado pela troca" 401 .error.code unauthorized
req GET /me "$ANA"
check "token novo vale" 200
req POST /auth/login "" "{\"email\":\"ana-$R@smoke.test\",\"password\":\"novasenha1\"}"
check "login com a nova senha" 200

echo "== Recuperação de senha"
req POST /auth/password/forgot "" '{"email":"ninguem-'"$R"'@smoke.test"}'
check "email não cadastrado: mesma resposta" 204
req POST /auth/password/forgot "" "{\"email\":\"ANA-$R@smoke.test\"}"
check "pedir código" 204
req POST /auth/password/reset "" "{\"email\":\"ana-$R@smoke.test\",\"code\":\"000000\",\"new_password\":\"recuperada1\"}"
check "código errado" 400 .error.code invalid_reset_code
req POST /auth/password/reset "" "{\"email\":\"ana-$R@smoke.test\",\"code\":\"000000\",\"new_password\":\"curta\"}"
check "senha nova curta (validada antes do código)" 422 '.error.fields.new_password | length > 0' true
CODE=$(bash -c "${SMOKE_LOGS_CMD:-docker compose logs --no-log-prefix api}" 2>/dev/null |
  jq -Rr 'fromjson? | select(.to == "ana-'"$R"'@smoke.test") | .body' | grep -o 'senha é: [0-9]\{6\}' | tail -1 | grep -o '[0-9]\{6\}')
if [[ -n "$CODE" ]]; then
  req POST /auth/password/reset "" "{\"email\":\"ana-$R@smoke.test\",\"code\":\"$CODE\",\"new_password\":\"recuperada1\"}"
  check "redefinir com o código do email" 200 .user.name "Ana Souza" '.token | length > 20' true
  ANA=$(jq -r .token <<<"$BODY")
  req POST /auth/password/reset "" "{\"email\":\"ana-$R@smoke.test\",\"code\":\"$CODE\",\"new_password\":\"outra12345\"}"
  check "código já usado não vale de novo" 400 .error.code invalid_reset_code
  req POST /auth/login "" "{\"email\":\"ana-$R@smoke.test\",\"password\":\"recuperada1\"}"
  check "login com a senha redefinida" 200
else
  echo "  (código não encontrado no log da API: redefinição completa não testada)"
fi

echo "== Push tokens"
req PUT /me/push-tokens "$ANA" "{\"token\":\"ExponentPushToken[smoke-ana-$R]\"}"
check "registrar token" 204
req PUT /me/push-tokens "$ANA" "{\"token\":\"ExponentPushToken[smoke-ana-$R]\"}"
check "registrar token de novo (idempotente)" 204
req PUT /me/push-tokens "$ANA" '{"token":"xyz"}'
check "token inválido" 422 .error.fields.token "token de push inválido"

echo "== Locais pré-cadastrados"
req GET /venues "$ANA"
check "lista de locais (só ativos, em ordem)" 200 '[.venues[].id] | index("exemplo-arena-centro") != null' true '[.venues[].name] == ([.venues[].name] | sort)' true
req GET /venues ""
check "lista de locais exige login" 401

echo "== Eventos: criação e validação"
WHEN=$(at '+3 days 19:00')
req POST /events "$ANA" "{\"starts_at\":\"2020-01-01T10:00:00Z\",\"category\":\"C\",\"gender\":\"misto\",\"max_players\":3,\"venue_id\":\"\"}"
check "evento inválido" 422 '.error.fields | keys | join(",")' "max_players,starts_at,venue_id"
req POST /events "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"A\",\"gender\":\"livre\",\"max_players\":4,\"venue_id\":\"exemplo-arena-centro\",\"join\":true}"
check "criadora C não entra em evento A" 409 .error.code category_not_allowed
req POST /events "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"misto\",\"max_players\":4,\"venue_id\":\"exemplo-quadras-da-praca\",\"description\":\"Trazer bolas\",\"join\":true}"
check "criar misto C com join" 201 .registered_count 1 '.allowed_categories | join(",")' "B,C,D" '.spots_left_by_gender.feminino' 1 .is_registered true
MISTO=$(jq -r .id <<<"$BODY")
check "evento traz os dados do local" 201 .venue.name "Quadras da Praça (exemplo)" .venue.city "Cidade Exemplo"
req POST /events "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":4,\"venue_id\":\"arena-que-nao-existe\"}"
check "local fora da lista" 422 .error.fields.venue_id "local não cadastrado; escolha um da lista (GET /venues)"
req POST /events "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":4,\"location\":\"Rua qualquer, 123\"}"
check "texto livre de local não é mais aceito" 400 .error.code invalid_json

echo "== Inscrições: gênero, categoria, misto"
HUGO=$(register Hugo masculino C); PEDRO=$(register Pedro masculino D); LUCAS=$(register Lucas masculino C)
MARIA=$(register Maria feminino B); ZE=$(register Ze masculino A); EDU=$(register Edu masculino E)
req POST /events/$MISTO/registrations "$ZE"
check "categoria A em evento C" 409 .error.code category_not_allowed
req POST /events/$MISTO/registrations "$EDU"
check "categoria E em evento C" 409 .error.code category_not_allowed
req POST /events/$MISTO/registrations "$HUGO"
check "Hugo entra" 201 .registered_count 2
req POST /events/$MISTO/registrations "$HUGO"
check "inscrição duplicada" 409 .error.code already_registered
req POST /events/$MISTO/registrations "$PEDRO"
check "Pedro (D) entra" 201 '.spots_left_by_gender.masculino' 0
req POST /events/$MISTO/registrations "$LUCAS"
check "3º homem no misto de 4" 409 .error.code gender_spots_full
req POST /events/$MISTO/waitlist "$MARIA"
check "Maria na fila com vaga feminina livre" 409 .error.code event_has_spots
req POST /events/$MISTO/registrations "$MARIA"
check "Maria fecha o jogo" 201 .spots_left 0
req POST /events/$MISTO/registrations "$LUCAS"
check "jogo lotado" 409 .error.code event_full

echo "== Lista de espera e remoção"
req POST /events/$MISTO/waitlist "$LUCAS"
check "Lucas entra na fila" 201 .is_waitlisted true .waitlist_count 1
req POST /events/$MISTO/waitlist "$LUCAS"
check "fila duplicada" 409 .error.code already_waitlisted
req POST /events/$MISTO/waitlist "$ZE"
check "inelegível não entra na fila" 409 .error.code category_not_allowed
req DELETE /events/$MISTO/registrations/$(user_id "$PEDRO") "$HUGO"
check "não organizador remove" 403 .error.code forbidden
req DELETE /events/$MISTO/registrations/$(user_id "$EDU") "$ANA"
check "remover quem não está inscrito" 404 .error.code player_not_registered
req DELETE /events/$MISTO/registrations/$(user_id "$PEDRO") "$ANA"
check "Ana remove Pedro → Lucas promovido" 200 .registered_count 4 .waitlist_count 0
req GET /events/$MISTO "$LUCAS"
check "Lucas agora está inscrito" 200 .is_registered true '[.participants[].name] | join(",")' "Ana Souza,Hugo,Maria,Lucas"
req DELETE /events/$MISTO/waitlist/me "$LUCAS"
check "sair da fila sem estar nela" 409 .error.code not_waitlisted

echo "== Edição"
req PUT /events/$MISTO "$HUGO" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"misto\",\"max_players\":6,\"venue_id\":\"exemplo-arena-centro\"}"
check "não organizador edita" 403 .error.code forbidden
req PUT /events/$MISTO "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"feminino\",\"max_players\":4,\"venue_id\":\"exemplo-arena-centro\"}"
check "virar feminino com homens inscritos" 422 '.error.fields.gender | length > 0' true
req PUT /events/$MISTO "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"A\",\"gender\":\"misto\",\"max_players\":4,\"venue_id\":\"exemplo-arena-centro\"}"
check "categoria A com inscritos C" 422 '.error.fields.category | length > 0' true
req PUT /events/$MISTO "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"misto\",\"max_players\":3,\"venue_id\":\"exemplo-arena-centro\"}"
check "misto ímpar" 422 '.error.fields.max_players | length > 0' true
req PUT /events/$MISTO "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"misto\",\"max_players\":6,\"venue_id\":\"exemplo-areia-zona-sul\"}"
check "ampliar para 6" 200 .max_players 6 .venue.id exemplo-areia-zona-sul .venue.neighborhood "Zona Sul" .spots_left 2

echo "== Perfil incompatível com inscrição ativa"
req PATCH /me "$HUGO" '{"category":"A"}'
check "Hugo C → A inscrito em jogo C" 422 '.error.fields.category | length > 0' true
req PATCH /me "$HUGO" '{"gender":"feminino"}'
check "Hugo muda de gênero (3ª de 3 vagas femininas)" 200 .gender feminino
req PATCH /me "$HUGO" '{"gender":"masculino"}'
check "Hugo volta a masculino" 200 .gender masculino

echo "== Calendário e meus eventos"
FROM=$(at 'today 00:00'); TO=$(at '+30 days 00:00')
req GET "/events?from=$FROM&to=$TO&gender=misto&category=C" "$EDU"
check "calendário com filtros" 200 "[.events[].id] | index(\"$MISTO\") != null" true
req GET "/events?from=$FROM&to=$TO&eligible=true" "$HUGO"
check "elegíveis: Hugo (masc. C) vê o misto C" 200 "[.events[].id] | index(\"$MISTO\") != null" true .truncated false
req GET "/events?from=$FROM&to=$TO&eligible=true" "$EDU"
check "elegíveis: Edu (cat. E) não vê o misto C" 200 "[.events[].id] | index(\"$MISTO\") != null" false
req GET "/events?from=$FROM&to=$TO&q=zona%20S%C3%9AL" "$EDU"
check "busca no local sem diferenciar acento/maiúscula (\"zona SÚL\" → Areia Zona Sul)" 200 "[.events[].id] | index(\"$MISTO\") != null" true
req GET "/events?from=$FROM&to=$TO&q=nao-existe-$R" "$EDU"
check "busca sem resultado" 200 '.events | length' 0
req GET "/events?from=$FROM&to=$TO&venue_id=exemplo-areia-zona-sul" "$EDU"
check "filtro por local" 200 "[.events[].id] | index(\"$MISTO\") != null" true "[.events[].venue.id] | unique | join(\",\")" exemplo-areia-zona-sul
req GET "/events?eligible=sim" "$EDU"
check "eligible inválido" 400 .error.fields.eligible "use true ou false"
req GET "/events?from=amanha" "$EDU"
check "data inválida" 400 .error.code invalid_query
req GET "/events?from=$FROM&to=$(at '+200 days')" "$EDU"
check "intervalo > 93 dias" 422 .error.fields.to "intervalo máximo de 93 dias"
req GET /events/abc "$EDU"
check "id malformado" 404 .error.code not_found
req GET /me/events "$ANA"
check "/me/events" 200 "[.created[].id] | index(\"$MISTO\") != null" true "[.joined[].id] | index(\"$MISTO\") != null" true

echo "== Desistência e prazo de 2h"
req DELETE /events/$MISTO/registrations/me "$MARIA"
check "Maria desiste (>2h antes)" 204
req DELETE /events/$MISTO/registrations/me "$MARIA"
check "desistir sem estar inscrita" 409 .error.code not_registered
SOON=$(at '+90 minutes')
req POST /events "$ANA" "{\"starts_at\":\"$SOON\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":4,\"venue_id\":\"exemplo-arena-centro\"}"
check "evento em 1h30" 201
SOONID=$(jq -r .id <<<"$BODY")
req POST /events/$SOONID/registrations "$HUGO"
check "Hugo entra no evento em 1h30" 201
req DELETE /events/$SOONID/registrations/me "$HUGO"
check "desistir com menos de 2h" 409 .error.code leave_deadline_passed
req DELETE /events/$SOONID/registrations/$(user_id "$HUGO") "$ANA"
check "organizadora remove mesmo com menos de 2h" 200 .registered_count 0

echo "== Cancelamento"
req DELETE /events/$MISTO "$HUGO"
check "não organizador cancela" 403 .error.code forbidden
req DELETE /events/$MISTO "$ANA" '{"reason":"  Previsão de chuva  "}'
check "cancelar com motivo" 204
req GET /events/$MISTO "$ANA"
check "status cancelado + motivo" 200 .status cancelled .cancel_reason "Previsão de chuva"
req POST /events/$MISTO/registrations "$EDU"
check "entrar em evento cancelado" 409 .error.code event_cancelled
req DELETE /events/$MISTO "$ANA"
check "cancelar de novo" 409 .error.code event_cancelled
req DELETE /events/$SOONID "$ANA"
check "cancelar sem corpo" 204
req GET "/events?from=$FROM&to=$TO" "$EDU"
check "cancelado some do calendário" 200 "[.events[].id] | index(\"$MISTO\")" null

echo "== Exclusão de conta"
CAIO=$(register Caio masculino C); DUDA=$(register Duda masculino C)
req POST /events "$CAIO" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":2,\"venue_id\":\"exemplo-clube-beira-mar\",\"join\":true}"
CAIOEV=$(jq -r .id <<<"$BODY")
req POST /events/$CAIOEV/registrations "$DUDA"
req POST /events "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":2,\"venue_id\":\"exemplo-clube-beira-mar\",\"join\":true}"
ANAEV=$(jq -r .id <<<"$BODY")
req POST /events/$ANAEV/registrations "$CAIO"
req POST /events/$ANAEV/waitlist "$DUDA"
check "Duda na fila do jogo da Ana" 201 .is_waitlisted true
req DELETE /me "$CAIO" '{"password":"errada123"}'
check "excluir conta com senha errada" 422 .error.fields.password "senha incorreta"
req DELETE /me "$CAIO" '{"password":"senhaforte"}'
check "excluir conta" 204
req GET /me "$CAIO"
check "token da conta excluída" 401 .error.code unauthorized
req POST /auth/login "" "{\"email\":\"caio-$R@smoke.test\",\"password\":\"senhaforte\"}"
check "login da conta excluída" 401 .error.code invalid_credentials
req GET /events/$CAIOEV "$DUDA"
check "evento do Caio cancelado" 200 .status cancelled .cancel_reason "o organizador excluiu a conta"
req GET /events/$ANAEV "$DUDA"
check "vaga do Caio foi para a Duda" 200 .is_registered true .waitlist_count 0
req POST /auth/register "" "{\"name\":\"Caio\",\"email\":\"caio-$R@smoke.test\",\"password\":\"senhaforte\",\"gender\":\"masculino\",\"category\":\"C\"}"
check "email liberado para novo cadastro" 201

echo "== Logout"
req DELETE /me/push-tokens "$ANA" "{\"token\":\"ExponentPushToken[smoke-ana-$R]\"}"
check "remover token" 204

echo "== Caracteres de controle (regressão: o nulo virava erro 500)"
req POST /auth/login "" '{"email":"ana\u0000@x.com","password":"senhaforte1"}'
check "login com nulo no email" 401 .error.code invalid_credentials
req PATCH /me "$ANA" '{"name":"Ana\u0000"}'
check "nome com nulo" 422 .error.fields.name "contém caracteres inválidos"
req POST /events "$ANA" "{\"starts_at\":\"$WHEN\",\"category\":\"C\",\"gender\":\"livre\",\"max_players\":4,\"venue_id\":\"exemplo-arena-centro\",\"description\":\"b\\u0000\"}"
check "descrição com nulo" 422 '.error.fields | keys | join(",")' "description"
req PUT /me/push-tokens "$ANA" '{"token":"ExponentPushToken[a\u0000]"}'
check "token de push com nulo" 422 .error.code validation_error

echo
echo "Resultado: $PASS ok, $FAIL falha(s)"
((FAIL == 0))

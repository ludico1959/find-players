#!/usr/bin/env bash
# Dados de demonstração: 6 jogadores e 5 jogos nos próximos dias (um lotado com lista de espera).
# Usa a própria API, então todas as regras de negócio valem.
#
# Uso: scripts/seed.sh [BASE_URL]   (padrão: http://localhost:8080)
# Senha de todos os jogadores: demo1234
# Pode rodar de novo: usuários já existentes são reaproveitados e os jogos só são criados
# se a Ana ainda não tiver jogos futuros.
set -euo pipefail

B="${1:-http://localhost:8080}"
PASS="demo1234"
command -v jq >/dev/null || { echo "precisa do jq (sudo apt install jq)"; exit 1; }

api() { # api MÉTODO CAMINHO TOKEN [JSON] → corpo da resposta; falha em status >= 400
  local out status
  out=$(curl -s -w '\n%{http_code}' -X "$1" "$B$2" -H 'Content-Type: application/json' \
    ${3:+-H "Authorization: Bearer $3"} ${4:+-d "$4"})
  status=${out##*$'\n'}; out=${out%$'\n'*}
  if [ "$status" -ge 400 ]; then echo "ERRO $status em $1 $2: $out" >&2; return 1; fi
  printf '%s' "$out"
}

user() { # user NOME EMAIL GÊNERO CATEGORIA → token (cadastra ou faz login)
  local body
  body=$(jq -nc --arg n "$1" --arg e "$2" --arg p "$PASS" --arg g "$3" --arg c "$4" \
    '{name:$n,email:$e,password:$p,gender:$g,category:$c}')
  api POST /auth/register "" "$body" 2>/dev/null | jq -r .token ||
    api POST /auth/login "" "$(jq -nc --arg e "$2" --arg p "$PASS" '{email:$e,password:$p}')" | jq -r .token
}

when() { date -d "+$1 days $2" +%Y-%m-%dT%H:%M:%S%:z; }

event() { # event TOKEN DIAS HORA CATEGORIA GÊNERO VAGAS LOCAL DESCRIÇÃO → id
  api POST /events "$1" "$(jq -nc --arg s "$(when "$2" "$3")" --arg c "$4" --arg g "$5" \
    --argjson m "$6" --arg v "$7" --arg d "$8" \
    '{starts_at:$s,category:$c,gender:$g,max_players:$m,venue_id:$v,description:$d,join:true}')" | jq -r .id
}

join() { api POST "/events/$2/registrations" "$1" >/dev/null; }
waitlist() { api POST "/events/$2/waitlist" "$1" >/dev/null; }

curl -sf "$B/health" >/dev/null || { echo "API fora do ar em $B (rode: docker compose up -d)"; exit 1; }

echo "== Jogadores (senha: $PASS)"
ANA=$(user "Ana Souza" ana@demo.findplayers.dev feminino C)
BRUNO=$(user "Bruno Lima" bruno@demo.findplayers.dev masculino C)
CARLA=$(user "Carla Dias" carla@demo.findplayers.dev feminino B)
DIEGO=$(user "Diego Rocha" diego@demo.findplayers.dev masculino B)
ELISA=$(user "Elisa Martins" elisa@demo.findplayers.dev feminino D)
FABIO=$(user "Fábio Alves" fabio@demo.findplayers.dev masculino A)
for n in ana bruno carla diego elisa fabio; do echo "  $n@demo.findplayers.dev"; done

if [ "$(api GET /me/events "$ANA" | jq '.created | length')" -gt 0 ]; then
  echo "== Jogos já criados antes; nada a fazer."
  exit 0
fi

echo "== Jogos"
E1=$(event "$ANA" 1 19:00 C misto 4 exemplo-quadras-da-praca "Misto de quinta, trazer bolas")
join "$BRUNO" "$E1"; join "$CARLA" "$E1"; join "$DIEGO" "$E1"
waitlist "$ELISA" "$E1"
echo "  Misto C (Ana) — lotado, Elisa na lista de espera"

E2=$(event "$BRUNO" 2 18:30 D livre 4 exemplo-arena-centro "Jogo tranquilo para iniciantes")
join "$ELISA" "$E2"
echo "  Livre D (Bruno) — 2 vagas"

E3=$(event "$CARLA" 3 08:00 B feminino 2 exemplo-clube-beira-mar "Treino de sábado cedo")
join "$ANA" "$E3"
echo "  Feminino B (Carla) — lotado"

E4=$(event "$FABIO" 4 17:00 A masculino 4 exemplo-areia-zona-sul "Nível avançado")
join "$DIEGO" "$E4"
echo "  Masculino A (Fábio) — 2 vagas"

event "$DIEGO" 6 19:30 B livre 6 exemplo-arena-centro "Rodízio de duplas" >/dev/null
echo "  Livre B (Diego) — 5 vagas"

echo "Pronto. Entre no app com qualquer email acima e a senha $PASS."

# Guia do CI (`.github/workflows/ci.yml`)

Este guia explica o que é o arquivo de CI, como lê-lo linha a linha, como interpretar o resultado
no GitHub e como reproduzir cada passo na sua máquina.

---

## 1. O que é

**CI (Integração Contínua)** é a prática de verificar automaticamente cada mudança enviada ao
repositório. No GitHub isso é feito pelo **GitHub Actions**: a cada `git push` (ou Pull Request),
o GitHub cria máquinas virtuais Linux temporárias, baixa o código e executa os comandos descritos
em `.github/workflows/ci.yml`. Se algum comando falhar, a execução fica vermelha (❌); se tudo
passar, verde (✅).

O objetivo é garantir que **nada quebrado entre na branch `main`** sem alguém perceber — por
exemplo, uma mudança no backend que quebra uma rota usada pelo app.

### Vocabulário

| Termo | Significado | No nosso arquivo |
|---|---|---|
| **workflow** | o arquivo inteiro: um processo automatizado | `CI` |
| **trigger** (`on`) | o evento que dispara o workflow | push na `main` e Pull Requests |
| **job** | um conjunto de passos que roda em **uma máquina própria** | `test` e `e2e` (rodam **em paralelo**) |
| **runner** | a máquina virtual que executa o job | `ubuntu-latest` |
| **step** | um passo do job; roda em ordem; se falhar, os seguintes são pulados | `gofmt`, `go vet`, ... |
| **action** (`uses`) | um passo pronto, publicado por terceiros | `actions/checkout`, `actions/setup-go` |
| **service** | um container auxiliar que roda ao lado do job | o Postgres do job `test` |

---

## 2. Visão geral

```
git push ──▶ GitHub Actions
              │
              ├── job "test"  (máquina 1) ─ Postgres de serviço
              │     checkout → instala Go → gofmt → go vet → go mod tidy
              │     → migrações (up, down, up) → go test ./... (unitários + integração + contrato)
              │
              └── job "e2e"   (máquina 2)
                    checkout → docker compose up (db + migrate + api)
                    → aguarda /health → scripts/smoke.sh → procura erros no log
                    → (se falhou) imprime logs → derruba tudo
```

Os dois jobs são independentes: um pode falhar e o outro passar. O workflow só fica verde se
**ambos** passarem.

| Job | Pergunta que responde |
|---|---|
| `test` | O código está bem formatado, sem erros óbvios, e todos os testes automatizados passam? As migrações sobem e descem sem erro? |
| `e2e` | A aplicação **empacotada como em produção** (imagem Docker) sobe e todas as rotas respondem como esperado? |

---

## 3. Lendo o arquivo, bloco a bloco

YAML usa **indentação** (espaços, nunca tab) para indicar hierarquia; `chave: valor` define
propriedades; `- item` define itens de lista; `|` inicia um texto de várias linhas (um script).

### 3.1 Nome e gatilhos (linhas 1–6)

```yaml
name: CI

on:
  push:
    branches: [main]
  pull_request:
```

- `name`: nome exibido na aba **Actions** e no badge do README.
- `on.push.branches: [main]`: roda a cada push na branch `main`.
- `on.pull_request`: roda também quando um Pull Request é aberto ou atualizado (para qualquer
  branch de destino). Assim, uma mudança é testada **antes** de entrar na `main`.

### 3.2 Concorrência (linhas 8–10)

```yaml
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
```

- `${{ ... }}` é uma **expressão** do GitHub Actions; `github.ref` é a branch (ex.:
  `refs/heads/main`).
- Execuções do mesmo grupo (mesma branch) não rodam ao mesmo tempo: se você fizer dois pushes
  seguidos, a execução do primeiro é **cancelada** — só importa o resultado do código mais recente.
  Economiza tempo de máquina.

### 3.3 Permissões (linhas 12–13)

```yaml
permissions:
  contents: read
```

O GitHub entrega a cada execução um token de acesso ao repositório. Aqui ele é limitado a
**somente leitura**: o CI só precisa ler o código. É uma boa prática de segurança (princípio do
menor privilégio) — mesmo que uma action de terceiros fosse comprometida, não poderia alterar o
repositório.

### 3.4 Job `test` (linhas 16–72)

```yaml
jobs:
  test:
    name: Lint, unitários, integração e contrato
    runs-on: ubuntu-latest
    timeout-minutes: 15
```

- `test` é o identificador do job; `name` é o texto exibido no GitHub.
- `runs-on: ubuntu-latest`: máquina Linux mantida pelo GitHub (já vem com Docker, git, curl, jq).
- `timeout-minutes: 15`: se algo travar, o job é abortado em 15 min (o padrão seria 6 horas).

#### O Postgres de serviço (linhas 20–30)

```yaml
    services:
      postgres:
        image: postgres:17-alpine
        env:
          POSTGRES_USER: findplayers
          POSTGRES_PASSWORD: findplayers
          POSTGRES_DB: findplayers
        ports: ["5432:5432"]
        options: >-
          --health-cmd "pg_isready -U findplayers -d findplayers"
          --health-interval 3s --health-timeout 3s --health-retries 10
```

- Sobe um container do **mesmo Postgres usado no `docker-compose.yml`** (versão 17) antes dos passos.
- `env`: cria usuário, senha e banco. Não são segredos: é um banco descartável que só existe
  durante a execução.
- `ports: ["5432:5432"]`: expõe o banco em `localhost:5432` da máquina do job.
- `options`: parâmetros extras do `docker run`. O `--health-cmd` faz o GitHub **esperar o banco
  ficar pronto** (`pg_isready`) antes de começar os passos. O `>-` junta as linhas em uma só.

#### Variável de ambiente do job (linhas 31–32)

```yaml
    env:
      TEST_DATABASE_URL: postgres://findplayers:findplayers@localhost:5432/findplayers?sslmode=disable
```

Fica disponível para todos os passos do job. É ela que **liga os testes de integração e de
contrato**: sem essa variável, eles são pulados (`t.Skip`), como acontece quando você roda
`go test ./...` sem banco.

#### Passos

| Linhas | Passo | O que faz | Falha quando |
|---|---|---|---|
| 34 | `actions/checkout@v4` | Baixa o código do commit que disparou a execução. `@v4` fixa a versão da action. | — |
| 36–38 | `actions/setup-go@v5` | Instala o Go na versão do `go.mod` (`go-version-file`), assim o CI usa sempre a mesma versão do projeto. Também guarda o cache dos módulos entre execuções. | a versão não existe |
| 40–45 | `gofmt` | `gofmt -l .` lista arquivos fora da formatação padrão do Go. Se a lista não estiver vazia, imprime e sai com erro (`exit 1`). | algum `.go` não foi formatado |
| 47–48 | `go vet` | Análise estática: encontra erros comuns que compilam (ex.: `Printf` com argumentos errados, cópia de mutex). | `vet` encontrou problema |
| 50–53 | `go mod tidy` | Recalcula as dependências e, com `git diff --exit-code`, falha se `go.mod`/`go.sum` mudarem — ou seja, se alguém esqueceu de rodar `go mod tidy` ao adicionar/remover dependência. | dependências desatualizadas |
| 55–63 | Migrações | Define uma função `migrate` que roda a imagem oficial do golang-migrate apontando para o banco de serviço, e aplica **todas** as migrações, **desfaz todas** (`down -all`) e **aplica de novo**. Garante que todo `.up.sql` tem um `.down.sql` correto. `--network host` deixa o container enxergar o `localhost:5432` da máquina. | um `.up.sql` ou `.down.sql` com erro |
| 65–67 | Testes | `go test -race -count=1 ./...` roda **todos** os testes: unitários, integração dos repositórios (Postgres real) e o **teste de contrato OpenAPI**. `-count=1` desliga o cache de resultados. `-race` liga o **detector de corridas**: o Go instrumenta o código e acusa duas goroutines acessando a mesma memória sem sincronização (ex.: o hub do WebSocket, a fila de push, o limitador de tentativas). Exige compilador C — presente no GitHub, mas não nesta máquina, por isso localmente rodamos sem `-race`. | qualquer teste falhou ou uma corrida foi detectada |
| 69–72 | govulncheck | Ferramenta oficial do Go que cruza o código com o banco de vulnerabilidades conhecidas (vuln.go.dev). Só acusa vulnerabilidades em funções que o código **realmente chama**, não em qualquer dependência listada. Usa `@latest` porque versões antigas do verificador podem não entender um Go mais novo. | há vulnerabilidade conhecida no Go ou numa dependência usada (atualize a versão) |

### 3.5 Job `e2e` (linhas 74–109)

"e2e" = *end-to-end* (ponta a ponta): testa a aplicação inteira, de fora, como um cliente faria.

```yaml
  e2e:
    name: Docker Compose + smoke test
    runs-on: ubuntu-latest
    timeout-minutes: 15
    env:
      PUSH_DRIVER: log # nunca envia push de verdade no CI
      MAIL_DRIVER: log # nem email
      JWT_SECRET: ci-only-secret-not-used-anywhere-else-0123456789
```

- `PUSH_DRIVER: log` e `MAIL_DRIVER: log`: o `docker-compose.yml` lê essas variáveis; com `log`,
  notificações e emails só são registrados no log. O CI nunca deve falar com serviços externos.
  O `smoke.sh` lê o código de recuperação de senha desse log.
- `JWT_SECRET`: o compose não tem mais valor padrão (um segredo público permitiria forjar tokens),
  e no CI não existe `.env`. Este valor só vale dentro da máquina descartável do CI.

| Linhas | Passo | O que faz | Falha quando |
|---|---|---|---|
| 83 | checkout | Baixa o código. | — |
| 85–86 | Sobe a stack | `docker compose up -d --build`: constrói a **imagem Docker de produção** (o mesmo `Dockerfile`), sobe o Postgres, roda as migrações e inicia a API — exatamente como na sua máquina. | o build da imagem quebra, ou uma migração falha |
| 88–94 | Aguarda a API | Tenta `GET /health` uma vez por segundo, por até 30 s. `curl -sf` falha em status ≠ 2xx; `exit 0` encerra o passo com sucesso assim que a API responde. | a API não sobe em 30 s |
| 96–97 | Smoke test | Roda `scripts/smoke.sh`: 100 verificações que percorrem **todas as rotas** (cadastro, recuperação de senha, locais, eventos, busca, inscrições, lista de espera, cancelamento, exclusão de conta...). O script sai com código 1 se qualquer verificação falhar. | alguma rota não respondeu como esperado |
| 99–101 | Erros no log | Procura linhas `"level":"ERROR"` no log da API. Pega erros internos que não apareceram na resposta HTTP (ex.: falha ao processar uma notificação em segundo plano). `grep` encontrando algo → `exit 1`. | a API registrou algum erro |
| 103–105 | Logs em caso de falha | `if: failure()`: **só roda se um passo anterior falhou**. Imprime o log de todos os containers para facilitar o diagnóstico. | — |
| 107–109 | Derruba a stack | `if: always()`: roda **sempre**, mesmo após falha. `down -v` remove containers e o volume do banco. (Na máquina do GitHub isso é só higiene: ela é descartada no fim.) | — |

**Condições `if`** usadas: `failure()` = algum passo anterior falhou; `always()` = sempre. Sem
`if`, um passo só roda se todos os anteriores passaram.

---

## 4. Lendo o resultado no GitHub

1. Abra **https://github.com/ludico1959/find-players/actions**.
2. Cada linha é uma execução (um push ou PR), com o título do commit e o ícone ✅ / ❌ / 🟡 (rodando).
3. Clique numa execução → aparecem os dois jobs (`Lint, unitários, integração e contrato` e
   `Docker Compose + smoke test`).
4. Clique num job → cada passo é expansível e mostra a saída do terminal. O passo que falhou
   fica marcado com ❌; os seguintes aparecem como pulados (cinza).
5. Botão **Re-run jobs** (canto superior direito): roda de novo sem precisar de novo push — útil
   se a falha foi de rede.

Outros lugares onde o resultado aparece:
- **Badge** no topo do `README.md` (verde = último CI da `main` passou).
- Ícone ✅/❌ ao lado de cada commit na lista de commits.
- Em Pull Requests, na seção de *checks* — dá para configurar a `main` para **exigir** o CI verde
  antes do merge (Settings → Branches → Branch protection rules → *Require status checks to pass*).

### Onde procurar quando falha

| Passo vermelho | Onde está a explicação | Como corrigir |
|---|---|---|
| `gofmt` | lista dos arquivos impressa | `gofmt -w .` |
| `go vet` | arquivo:linha e a mensagem | corrigir o código apontado |
| `go mod tidy` | o diff do `go.mod`/`go.sum` | `go mod tidy` e commitar os dois arquivos |
| Migrações | mensagem SQL do golang-migrate | corrigir o `.sql` indicado |
| Testes | `--- FAIL: NomeDoTeste` e a mensagem do `t.Errorf` | rodar o teste localmente (seção 5) |
| Smoke test | linhas com `✘` e o corpo da resposta | reproduzir com a stack local (seção 5) |
| Erros no log | a linha de erro impressa pelo `grep` | ver o passo "Logs em caso de falha" |

---

## 5. Reproduzindo localmente

O CI só executa comandos que você também pode executar. Pré-requisitos: Docker, Go 1.27+, `curl`
e `jq` (veja o `README.md`). No Linux deste projeto, o Go está em `/usr/local/go/bin`:

```bash
export PATH=$PATH:/usr/local/go/bin
cd find-players
```

### 5.1 Job `test`

> ⚠️ O passo de migrações roda `down -all`, que **apaga todas as tabelas**. Por isso usamos um
> Postgres **temporário na porta 5433**, separado do banco de desenvolvimento (5432).

```bash
# 1. Postgres temporário, igual ao serviço do CI
docker run -d --rm --name ci-postgres \
  -e POSTGRES_USER=findplayers -e POSTGRES_PASSWORD=findplayers -e POSTGRES_DB=findplayers \
  -p 5433:5432 postgres:17-alpine
sleep 5   # tempo para o banco iniciar

export TEST_DATABASE_URL="postgres://findplayers:findplayers@localhost:5433/findplayers?sslmode=disable"

# 2. gofmt (nenhuma saída = ok)
gofmt -l .

# 3. go vet
go vet ./...

# 4. go mod tidy (nenhuma saída do diff = ok)
go mod tidy && git diff --exit-code go.mod go.sum

# 5. Migrações: sobe, desce, sobe
migrate() {
  docker run --rm --network host -v "$PWD/migrations:/migrations:ro" \
    migrate/migrate:v4.18.3 -path=/migrations -database "$TEST_DATABASE_URL" "$@"
}
migrate up && migrate down -all && migrate up

# 6. Todos os testes (no CI, com -race: exige gcc instalado)
go test -count=1 ./...

# 7. Remove o banco temporário
docker stop ci-postgres
```

Resultado esperado no passo 6: dez linhas `ok` (uma por pacote com testes). Para ver cada teste:
`go test -count=1 -v ./...`; para um só: `go test -count=1 -v -run NomeDoTeste ./internal/...`.

> Se o Docker exigir `sudo` ou der "permission denied", veja a nota sobre o grupo `docker` no
> README. Nesta máquina, enquanto a sessão não for reaberta, dá para usar `sg docker -c "comando"`.

### 5.2 Job `e2e`

```bash
# requer o .env com JWT_SECRET (veja o README)
PUSH_DRIVER=log MAIL_DRIVER=log docker compose up -d --build

# aguarda a API (até 30 s)
for i in $(seq 1 30); do curl -sf localhost:8080/health && break; sleep 1; done

scripts/smoke.sh                                   # → Resultado: 100 ok, 0 falha(s)

docker compose logs api | grep '"level":"ERROR"'   # nenhuma saída = ok

docker compose down        # use "down -v" só se quiser apagar o banco local
```

> Diferença em relação ao CI: localmente o banco tem dados de execuções anteriores. O
> `smoke.sh` cria usuários com emails aleatórios, então funciona com banco cheio ou vazio.

Se as portas 8080/5432 estiverem ocupadas, rode a stack num projeto separado com outras portas:

```bash
COMPOSE_PROJECT_NAME=citest API_PORT=18080 POSTGRES_PORT=15432 PUSH_DRIVER=log MAIL_DRIVER=log docker compose up -d --build
SMOKE_LOGS_CMD="COMPOSE_PROJECT_NAME=citest docker compose logs --no-log-prefix api" scripts/smoke.sh http://localhost:18080
COMPOSE_PROJECT_NAME=citest docker compose down -v
```

### 5.3 Rodar o workflow inteiro localmente (opcional)

A ferramenta [`act`](https://github.com/nektos/act) executa o próprio `ci.yml` em containers,
simulando o GitHub (`act push`). É útil para testar mudanças **no arquivo de CI**; para testar o
código, os comandos acima são mais simples e rápidos.

---

## 6. Alterando o CI

- Edite `.github/workflows/ci.yml`, faça commit e push: a nova versão já vale para esse push.
- Cuidado com a indentação: um espaço errado muda o significado ou invalida o arquivo (o GitHub
  mostra o erro na aba Actions). Editores como o VS Code com a extensão *GitHub Actions* validam
  o arquivo enquanto você digita.
- Ideias de evolução (fora do escopo atual):
  - **CD (entrega contínua)**: um terceiro job, só na `main` e após `test` e `e2e`
    (`needs: [test, e2e]`), que publica a imagem no GitHub Container Registry e atualiza o servidor.
  - **Cobertura de testes**: `go test -coverprofile=coverage.out ./...` e publicar o relatório.
  - **Proteção da branch**: exigir CI verde para merge na `main` (seção 4).

### Dependabot (`.github/dependabot.yml`)

Não é parte do workflow, mas trabalha junto com ele: o GitHub verifica toda semana se saiu versão
nova das dependências Go (e, todo mês, das actions e da imagem Docker) e abre um **pull request**
com a atualização. O CI roda nesse PR; se ficar verde, é seguro aceitar. Para ativar os alertas de
segurança: repositório → *Settings* → *Code security* → *Dependabot alerts*.

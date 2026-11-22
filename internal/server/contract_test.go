package server

// Teste de contrato: percorre os fluxos da API real (Postgres) e valida cada resposta
// contra api/openapi.yaml — status documentado, campos obrigatórios, tipos, enums e
// ausência de campos não documentados. Pulado se TEST_DATABASE_URL não estiver definida.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"find-players/api"
	"find-players/internal/adapters/postgres"
	"find-players/internal/config"
)

type contract struct {
	t       *testing.T
	srv     *httptest.Server
	doc     *openapi3.T
	router  routers.Router
	covered map[string]bool // "MÉTODO /caminho" exercitados
	userIDs []string
	suffix  string
	logs    *syncBuffer // log da API: com MAIL_DRIVER=log, os emails aparecem aqui
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

var resetCodeRe = regexp.MustCompile(`senha é: (\d{6})`)

// lastResetCode devolve o código do último email de recuperação registrado no log.
func (c *contract) lastResetCode() string {
	c.t.Helper()
	m := resetCodeRe.FindAllStringSubmatch(c.logs.String(), -1)
	if len(m) == 0 {
		c.t.Fatal("nenhum email de recuperação no log")
	}
	return m[len(m)-1][1]
}

func newContract(t *testing.T) *contract {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de contrato")
	}
	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		JWTSecret:  "contract-test-secret-0123456789abcdef",
		JWTTTL:     time.Hour,
		PushDriver: "log",
		MailDriver: "log",
		Location:   time.UTC,
		BcryptCost: 4,
	}
	logs := &syncBuffer{}
	app, err := New(cfg, pool, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler)

	doc, err := openapi3.NewLoader().LoadFromData(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	// O servidor de teste tem outra URL; as rotas são casadas só pelo caminho.
	doc.Servers = openapi3.Servers{{URL: srv.URL}}
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}

	c := &contract{t: t, srv: srv, doc: doc, router: router, covered: map[string]bool{}, logs: logs,
		suffix: fmt.Sprintf("%d@contract.test", time.Now().UnixNano())}
	t.Cleanup(func() {
		srv.Close()
		app.Close()
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, c.userIDs)
		pool.Close()
	})
	return c
}

// call faz a requisição, valida a resposta contra a especificação e devolve o corpo decodificado.
// validRequest=false para requisições propositalmente inválidas (testam respostas de erro).
func (c *contract) call(method, path, token string, body any, wantStatus int, validRequest bool) map[string]any {
	c.t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, c.srv.URL+path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	respBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: status %d (esperado %d): %s", method, path, resp.StatusCode, wantStatus, respBody)
	}

	route, params, err := c.router.FindRoute(req)
	if err != nil {
		c.t.Fatalf("%s %s: rota não documentada: %v", method, path, err)
	}
	c.covered[strings.ToUpper(method)+" "+route.Path] = true

	// FindRoute consome nada do corpo; recria-o para a validação da requisição.
	req.Body = io.NopCloser(bytes.NewReader(raw))
	in := &openapi3filter.RequestValidationInput{
		Request: req, PathParams: params, Route: route,
		Options: &openapi3filter.Options{
			AuthenticationFunc:    openapi3filter.NoopAuthenticationFunc,
			IncludeResponseStatus: true, // status não documentado é erro
		},
	}
	if validRequest {
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
			c.t.Errorf("%s %s: requisição fora da especificação: %v", method, path, err)
		}
	}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in, Status: resp.StatusCode, Header: resp.Header,
		Body:    io.NopCloser(bytes.NewReader(respBody)),
		Options: in.Options, // ResponseValidationInput tem Options próprio
	}
	out.SetBodyBytes(respBody)
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		c.t.Errorf("%s %s → %d: resposta fora da especificação: %v", method, path, resp.StatusCode, err)
	}

	var decoded map[string]any
	if len(respBody) > 0 {
		_ = json.Unmarshal(respBody, &decoded)
		c.checkNoUndocumentedFields(route, resp.StatusCode, decoded, method+" "+path)
	}
	return decoded
}

// checkNoUndocumentedFields acusa campos presentes na resposta e ausentes do schema.
func (c *contract) checkNoUndocumentedFields(route *routers.Route, status int, body any, where string) {
	op := route.Operation
	ref := op.Responses.Status(status)
	if ref == nil || ref.Value == nil {
		return
	}
	mt := ref.Value.Content.Get("application/json")
	if mt == nil || mt.Schema == nil {
		return
	}
	for _, p := range undocumented(mt.Schema.Value, body, "") {
		c.t.Errorf("%s: campo não documentado %q", where, p)
	}
}

func undocumented(s *openapi3.Schema, v any, path string) []string {
	if s == nil {
		return nil
	}
	switch val := v.(type) {
	case map[string]any:
		props := map[string]*openapi3.SchemaRef{}
		for k, p := range s.Properties {
			props[k] = p
		}
		for _, sub := range s.AllOf {
			for k, p := range sub.Value.Properties {
				props[k] = p
			}
		}
		free := s.AdditionalProperties.Schema != nil ||
			(s.AdditionalProperties.Has != nil && *s.AdditionalProperties.Has)
		var out []string
		for k, child := range val {
			p, ok := props[k]
			switch {
			case ok:
				out = append(out, undocumented(p.Value, child, path+"."+k)...)
			case !free:
				out = append(out, path+"."+k)
			}
		}
		return out
	case []any:
		if s.Items == nil {
			return nil
		}
		var out []string
		for i, item := range val {
			out = append(out, undocumented(s.Items.Value, item, fmt.Sprintf("%s[%d]", path, i))...)
		}
		return out
	}
	return nil
}

func (c *contract) register(name, gender, category string) (token, id string) {
	c.t.Helper()
	res := c.call("POST", "/auth/register", "", map[string]any{
		"name": name, "email": strings.ToLower(name) + "-" + c.suffix, "password": "senhaforte",
		"gender": gender, "category": category,
	}, 201, true)
	user := res["user"].(map[string]any)
	id = user["id"].(string)
	c.userIDs = append(c.userIDs, id)
	return res["token"].(string), id
}

func TestContract_AllRoutesMatchOpenAPI(t *testing.T) {
	c := newContract(t)
	when := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Minute).Format(time.RFC3339)
	soon := time.Now().Add(90 * time.Minute).UTC().Truncate(time.Minute).Format(time.RFC3339)

	// Saúde e autenticação
	c.call("GET", "/health", "", nil, 200, true)
	ana, _ := c.register("Ana", "feminino", "C")
	c.call("POST", "/auth/register", "", map[string]any{"name": "Ana", "email": "ana-" + c.suffix,
		"password": "senhaforte", "gender": "feminino", "category": "C"}, 409, true)
	c.call("POST", "/auth/register", "", map[string]any{"name": "", "email": "x", "password": "1",
		"gender": "livre", "category": "F"}, 422, false)
	c.call("POST", "/auth/register", "", map[string]any{"admin": true}, 400, false)
	c.call("POST", "/auth/login", "", map[string]any{"email": "ana-" + c.suffix, "password": "senhaforte"}, 200, true)
	c.call("POST", "/auth/login", "", map[string]any{"email": "ana-" + c.suffix, "password": "errada123"}, 401, true)
	c.call("GET", "/me", "", nil, 401, false)
	c.call("GET", "/me", ana, nil, 200, true)

	// Conta
	c.call("PATCH", "/me", ana, map[string]any{"name": "Ana Souza"}, 200, true)
	c.call("PATCH", "/me", ana, map[string]any{"category": "Z"}, 422, false)
	c.call("PUT", "/me/password", ana, map[string]any{"current_password": "errada123", "new_password": "novasenha1"}, 422, true)
	ana = c.call("PUT", "/me/password", ana, map[string]any{"current_password": "senhaforte", "new_password": "novasenha1"}, 200, true)["token"].(string)
	c.call("GET", "/me", ana, nil, 200, true) // token novo vale

	// Recuperação de senha
	anaEmail := "ana-" + c.suffix
	c.call("POST", "/auth/password/forgot", "", map[string]any{"email": "ninguem-" + c.suffix}, 204, true)
	c.call("POST", "/auth/password/forgot", "", map[string]any{"email": anaEmail}, 204, true)
	c.call("POST", "/auth/password/forgot", "", map[string]any{}, 204, false)
	c.call("POST", "/auth/password/forgot", "", map[string]any{"emial": anaEmail}, 400, false)
	code := c.lastResetCode()
	c.call("POST", "/auth/password/reset", "", map[string]any{"email": anaEmail, "code": "12ab", "new_password": "outrasenha1"}, 400, false)
	c.call("POST", "/auth/password/reset", "", map[string]any{"email": anaEmail, "code": code, "new_password": "curta"}, 422, false)
	ana = c.call("POST", "/auth/password/reset", "", map[string]any{"email": anaEmail, "code": code, "new_password": "outrasenha1"}, 200, true)["token"].(string)
	c.call("POST", "/auth/password/reset", "", map[string]any{"email": anaEmail, "code": code, "new_password": "outrasenha1"}, 400, true) // já usado
	c.call("POST", "/auth/login", "", map[string]any{"email": anaEmail, "password": "outrasenha1"}, 200, true)

	// Push
	tok := map[string]any{"token": "ExponentPushToken[contract-" + c.suffix + "]"}
	c.call("PUT", "/me/push-tokens", ana, tok, 204, true)
	c.call("PUT", "/me/push-tokens", ana, map[string]any{"token": "xyz"}, 422, true)
	c.call("DELETE", "/me/push-tokens", ana, tok, 204, true)

	// Eventos
	c.call("POST", "/events", ana, map[string]any{"starts_at": "2020-01-01T10:00:00Z", "category": "C",
		"gender": "misto", "max_players": 4, "venue_id": "exemplo-arena-centro"}, 422, true)
	c.call("POST", "/events", ana, map[string]any{"starts_at": when, "category": "A", "gender": "livre",
		"max_players": 4, "venue_id": "exemplo-arena-centro", "join": true}, 409, true)
	ev := c.call("POST", "/events", ana, map[string]any{"starts_at": when, "category": "C", "gender": "misto",
		"max_players": 4, "venue_id": "exemplo-quadras-da-praca", "description": "Trazer bolas", "join": true}, 201, true)
	id := ev["id"].(string)
	c.call("GET", "/events", ana, nil, 200, true)
	c.call("GET", "/events?gender=misto&category=C", ana, nil, 200, true)
	c.call("GET", "/events?eligible=true&q=arena", ana, nil, 200, true)
	c.call("GET", "/events?venue_id=exemplo-quadras-da-praca&q=praca", ana, nil, 200, true)
	c.call("GET", "/venues", ana, nil, 200, true)
	c.call("GET", "/venues", "", nil, 401, false)
	c.call("POST", "/events", ana, map[string]any{"starts_at": when, "category": "C", "gender": "livre",
		"max_players": 4, "venue_id": "local-que-nao-existe"}, 422, true)
	c.call("GET", "/events?eligible=talvez", ana, nil, 400, false)
	c.call("GET", "/events?from=amanha", ana, nil, 400, false)
	c.call("GET", "/events/"+id, ana, nil, 200, true)
	c.call("GET", "/events/00000000-0000-0000-0000-000000000000", ana, nil, 404, true)

	// Inscrições e lista de espera
	hugo, _ := c.register("Hugo", "masculino", "C")
	pedro, pedroID := c.register("Pedro", "masculino", "D")
	lucas, _ := c.register("Lucas", "masculino", "C")
	maria, _ := c.register("Maria", "feminino", "B")
	c.call("POST", "/events/"+id+"/registrations", hugo, nil, 201, true)
	c.call("POST", "/events/"+id+"/registrations", hugo, nil, 409, true)
	c.call("POST", "/events/"+id+"/registrations", pedro, nil, 201, true)
	c.call("POST", "/events/"+id+"/registrations", maria, nil, 201, true)
	c.call("POST", "/events/"+id+"/waitlist", lucas, nil, 201, true)
	c.call("POST", "/events/"+id+"/waitlist", lucas, nil, 409, true)
	c.call("GET", "/events/"+id, lucas, nil, 200, true) // com waitlist preenchida
	c.call("GET", "/me/events", lucas, nil, 200, true)
	c.call("DELETE", "/events/"+id+"/registrations/"+pedroID, hugo, nil, 403, true)
	c.call("DELETE", "/events/"+id+"/registrations/"+pedroID, ana, nil, 200, true) // Lucas promovido
	c.call("DELETE", "/events/"+id+"/waitlist/me", lucas, nil, 409, true)
	c.call("POST", "/events/"+id+"/waitlist", pedro, nil, 201, true)
	c.call("DELETE", "/events/"+id+"/waitlist/me", pedro, nil, 204, true)

	// Edição
	upd := map[string]any{"starts_at": when, "category": "C", "gender": "misto", "max_players": 6, "venue_id": "exemplo-areia-zona-sul"}
	c.call("PUT", "/events/"+id, hugo, upd, 403, true)
	upd2 := map[string]any{"starts_at": when, "category": "C", "gender": "feminino", "max_players": 4, "venue_id": "exemplo-arena-centro"}
	c.call("PUT", "/events/"+id, ana, upd2, 422, true)
	c.call("PUT", "/events/"+id, ana, upd, 200, true)

	// Desistência e prazo de 2h
	c.call("DELETE", "/events/"+id+"/registrations/me", maria, nil, 204, true)
	c.call("DELETE", "/events/"+id+"/registrations/me", maria, nil, 409, true)
	soonEv := c.call("POST", "/events", ana, map[string]any{"starts_at": soon, "category": "C", "gender": "livre",
		"max_players": 4, "venue_id": "exemplo-arena-centro"}, 201, true)
	c.call("POST", "/events/"+soonEv["id"].(string)+"/registrations", hugo, nil, 201, true)
	c.call("DELETE", "/events/"+soonEv["id"].(string)+"/registrations/me", hugo, nil, 409, true)

	// Cancelamento
	c.call("DELETE", "/events/"+id, ana, map[string]any{"reason": "Previsão de chuva"}, 204, true)
	c.call("DELETE", "/events/"+id, ana, nil, 409, true)
	c.call("GET", "/events/"+id, ana, nil, 200, true) // cancel_reason preenchido

	// WebSocket sem token
	c.call("GET", "/ws", "", nil, 401, false)

	// Exclusão de conta
	c.call("DELETE", "/me", maria, map[string]any{"password": "errada123"}, 422, true)
	c.call("DELETE", "/me", maria, map[string]any{"password": "senhaforte"}, 204, true)
	c.call("GET", "/me", maria, nil, 401, true)

	// Toda rota documentada (exceto o upgrade do WebSocket, testado no pacote http) foi exercitada.
	var missing []string
	for path, item := range c.doc.Paths.Map() {
		for method := range item.Operations() {
			if key := strings.ToUpper(method) + " " + path; !c.covered[key] {
				missing = append(missing, key)
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("rotas documentadas não cobertas pelo teste de contrato: %v", missing)
	}
}

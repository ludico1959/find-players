package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORS(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := cors([]string{"http://localhost:8081"}, ok)
	do := func(method, origin, reqMethod string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/events", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if reqMethod != "" {
			r.Header.Set("Access-Control-Request-Method", reqMethod)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w := do("OPTIONS", "http://localhost:8081", "POST")
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:8081" ||
		w.Header().Get("Access-Control-Allow-Headers") != "Authorization, Content-Type" {
		t.Errorf("preflight da origem liberada: %d %v", w.Code, w.Header())
	}

	w = do("GET", "http://localhost:8081", "")
	if w.Code != http.StatusTeapot || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:8081" ||
		w.Header().Get("Access-Control-Expose-Headers") != "Retry-After" {
		t.Errorf("requisição da origem liberada: %d %v", w.Code, w.Header())
	}

	for _, origin := range []string{"https://site-malicioso.example", "http://localhost:8081.example", ""} {
		w = do("OPTIONS", origin, "POST")
		if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Code != http.StatusTeapot {
			t.Errorf("origem %q não deveria ser liberada: %d %v", origin, w.Code, w.Header())
		}
	}
	if w.Header().Get("Vary") != "Origin" {
		t.Errorf("Vary: Origin sempre presente: %v", w.Header())
	}

	// Sem origens configuradas: o handler original, sem nenhum cabeçalho a mais.
	w = httptest.NewRecorder()
	r := httptest.NewRequest("OPTIONS", "/events", nil)
	r.Header.Set("Origin", "http://localhost:8081")
	cors(nil, ok).ServeHTTP(w, r)
	if len(w.Header()) != 0 {
		t.Errorf("CORS desativado não deveria alterar cabeçalhos: %v", w.Header())
	}
}

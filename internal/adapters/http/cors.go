package http

import (
	"net/http"
	"slices"
)

// cors libera o acesso pelo navegador (ex.: Expo Web em http://localhost:8081) às origens
// configuradas em CORS_ALLOWED_ORIGINS. O app nativo (Android/iOS) não precisa de CORS:
// é uma regra que só o navegador aplica. Sem origens configuradas, nada muda.
//
// Não há cookies (a autenticação é pelo cabeçalho Authorization), então não é usado
// Access-Control-Allow-Credentials.
func cors(allowed []string, next http.Handler) http.Handler {
	if len(allowed) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin") // a resposta muda conforme a origem: caches não podem misturar
		origin := r.Header.Get("Origin")
		if origin == "" || !slices.Contains(allowed, origin) {
			next.ServeHTTP(w, r) // sem cabeçalhos CORS: o navegador bloqueia a leitura
			return
		}
		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Access-Control-Expose-Headers", "Retry-After")

		// Pré-verificação (preflight): o navegador pergunta antes de enviar Authorization/JSON.
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

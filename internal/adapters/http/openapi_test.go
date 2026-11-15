package http

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"find-players/api"
)

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(api.OpenAPI)
	if err != nil {
		t.Fatalf("openapi.yaml não carrega: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("openapi.yaml inválido: %v", err)
	}
	return doc
}

// TestRoutesMatchOpenAPI garante que toda rota do router está documentada e vice-versa.
func TestRoutesMatchOpenAPI(t *testing.T) {
	doc := loadSpec(t)

	var documented []string
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			documented = append(documented, strings.ToUpper(method)+" "+path)
		}
	}

	var registered []string
	for _, rt := range (Deps{}).routes() {
		if !rt.undocumented {
			registered = append(registered, rt.pattern)
		}
	}

	for _, r := range registered {
		if !slices.Contains(documented, r) {
			t.Errorf("rota %q existe no router mas não em api/openapi.yaml", r)
		}
	}
	for _, d := range documented {
		if !slices.Contains(registered, d) {
			t.Errorf("rota %q está em api/openapi.yaml mas não existe no router", d)
		}
	}
}

// TestPublicRoutesMatchSecurity: rotas sem autenticação no router devem ter security: [] na especificação.
func TestPublicRoutesMatchSecurity(t *testing.T) {
	doc := loadSpec(t)
	for _, rt := range (Deps{}).routes() {
		if rt.undocumented {
			continue
		}
		method, path, _ := strings.Cut(rt.pattern, " ")
		op := doc.Paths.Find(path).GetOperation(method)
		specPublic := op.Security != nil && len(*op.Security) == 0
		if rt.pattern == "GET /ws" {
			continue // autentica por conta própria (header ou ?token=); documentado como protegido
		}
		if specPublic != rt.public {
			t.Errorf("%s: público no router=%v, na especificação=%v", rt.pattern, rt.public, specPublic)
		}
	}
}

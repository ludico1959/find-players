// Package api contém a especificação OpenAPI da API, embutida no binário.
package api

import _ "embed"

// OpenAPI é o conteúdo de openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte

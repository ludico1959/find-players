package domain

// Textos livres (nome, local, descrição, motivo) não podem conter caracteres de controle:
// não têm significado para quem lê e o caractere nulo (U+0000) nem pode ser gravado em
// colunas de texto do PostgreSQL. Descrição e motivo aceitam quebras de linha e tabulação.

const invalidTextMsg = "contém caracteres inválidos"

// HasControlChars informa se s contém caracteres de controle. Com multiline, quebras de
// linha (\n, \r) e tabulação (\t) são permitidas.
func HasControlChars(s string, multiline bool) bool {
	for _, r := range s {
		if multiline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return true
		}
	}
	return false
}

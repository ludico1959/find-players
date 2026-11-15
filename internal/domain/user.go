package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// Gender é o gênero do jogador. O gênero aceito em um evento (EventGender, fase 3)
// inclui também "misto" e "livre".
type Gender string

const (
	GenderMasculino Gender = "masculino"
	GenderFeminino  Gender = "feminino"
)

func (g Gender) Valid() bool {
	return g == GenderMasculino || g == GenderFeminino
}

// Category é o nível do jogador e da partida, de A (mais alto) a E.
// Deve bater com a CHECK constraint em migrations/000003_categories_a_to_e.up.sql.
type Category string

const (
	CategoryA Category = "A"
	CategoryB Category = "B"
	CategoryC Category = "C"
	CategoryD Category = "D"
	CategoryE Category = "E"
)

// Categories lista as categorias da mais alta (A) para a mais baixa (E).
var Categories = []Category{CategoryA, CategoryB, CategoryC, CategoryD, CategoryE}

// rank retorna a posição da categoria (A=0 ... E=4), ou -1 se inválida.
func (c Category) rank() int {
	for i, cat := range Categories {
		if c == cat {
			return i
		}
	}
	return -1
}

func (c Category) Valid() bool { return c.rank() >= 0 }

// CanPlayIn informa se um jogador desta categoria pode jogar em um evento da categoria
// informada: a própria, uma acima ou uma abaixo (ex.: jogador C joga em B, C e D).
func (c Category) CanPlayIn(event Category) bool {
	p, e := c.rank(), event.rank()
	if p < 0 || e < 0 {
		return false
	}
	return p-e >= -1 && p-e <= 1
}

// AllowedPlayers retorna as categorias de jogador aceitas em um evento desta categoria.
func (c Category) AllowedPlayers() []Category {
	var out []Category
	for _, p := range Categories {
		if p.CanPlayIn(c) {
			out = append(out, p)
		}
	}
	return out
}

const (
	PasswordMinLength = 8
	// bcrypt ignora tudo além de 72 bytes; rejeitamos para não dar falsa sensação de segurança.
	PasswordMaxBytes = 72
	NameMaxLength    = 100
	EmailMaxLength   = 254
)

type User struct {
	ID           string
	Name         string
	Email        string
	PasswordHash string
	Gender       Gender
	Category     Category
	CreatedAt    time.Time
}

// NewUserInput são os dados brutos de cadastro.
type NewUserInput struct {
	Name     string
	Email    string
	Password string
	Gender   Gender
	Category Category
}

// NormalizeEmail remove espaços e coloca em minúsculas.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Validate normaliza os campos e valida as regras de cadastro.
// O hash da senha é responsabilidade da camada de aplicação.
func (in *NewUserInput) Validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = NormalizeEmail(in.Email)

	var v validator

	switch n := utf8.RuneCountInString(in.Name); {
	case n == 0:
		v.add("name", "obrigatório")
	case n > NameMaxLength:
		v.add("name", "deve ter no máximo 100 caracteres")
	}

	if in.Email == "" {
		v.add("email", "obrigatório")
	} else if len(in.Email) > EmailMaxLength || !isValidEmail(in.Email) {
		v.add("email", "formato inválido")
	}

	switch {
	case utf8.RuneCountInString(in.Password) < PasswordMinLength:
		v.add("password", "deve ter pelo menos 8 caracteres")
	case len(in.Password) > PasswordMaxBytes:
		v.add("password", "deve ter no máximo 72 bytes")
	}

	if !in.Gender.Valid() {
		v.add("gender", "valor inválido")
	}
	if !in.Category.Valid() {
		v.add("category", "valor inválido")
	}

	return v.err()
}

func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	// ParseAddress aceita "Nome <a@b>"; exigimos o endereço puro e com domínio.
	return err == nil && addr.Address == email && strings.Contains(email[strings.LastIndex(email, "@")+1:], ".")
}

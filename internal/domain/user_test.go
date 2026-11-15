package domain

import (
	"errors"
	"strings"
	"testing"
)

func validInput() NewUserInput {
	return NewUserInput{
		Name:     "Ana Souza",
		Email:    "ana@example.com",
		Password: "senhaforte",
		Gender:   GenderFeminino,
		Category: CategoryC,
	}
}

func TestNewUserInput_Validate_OK_Normalizes(t *testing.T) {
	in := validInput()
	in.Name = "  Ana Souza  "
	in.Email = "  Ana@Example.COM "

	if err := in.Validate(); err != nil {
		t.Fatalf("esperava sem erro, veio %v", err)
	}
	if in.Name != "Ana Souza" {
		t.Errorf("nome não foi normalizado: %q", in.Name)
	}
	if in.Email != "ana@example.com" {
		t.Errorf("email não foi normalizado: %q", in.Email)
	}
}

func TestNewUserInput_Validate_Errors(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*NewUserInput)
		field  string
	}{
		{"nome vazio", func(in *NewUserInput) { in.Name = "   " }, "name"},
		{"nome longo", func(in *NewUserInput) { in.Name = strings.Repeat("a", 101) }, "name"},
		{"email vazio", func(in *NewUserInput) { in.Email = "" }, "email"},
		{"email sem @", func(in *NewUserInput) { in.Email = "ana.example.com" }, "email"},
		{"email sem domínio com ponto", func(in *NewUserInput) { in.Email = "ana@localhost" }, "email"},
		{"email com nome", func(in *NewUserInput) { in.Email = "Ana <ana@example.com>" }, "email"},
		{"senha curta", func(in *NewUserInput) { in.Password = "1234567" }, "password"},
		{"senha acima de 72 bytes", func(in *NewUserInput) { in.Password = strings.Repeat("a", 73) }, "password"},
		{"gênero de evento não vale para usuário", func(in *NewUserInput) { in.Gender = "misto" }, "gender"},
		{"gênero vazio", func(in *NewUserInput) { in.Gender = "" }, "gender"},
		{"categoria inválida", func(in *NewUserInput) { in.Category = "F" }, "category"},
		{"categoria minúscula", func(in *NewUserInput) { in.Category = "a" }, "category"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validInput()
			tt.modify(&in)

			err := in.Validate()
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("esperava ValidationError, veio %v", err)
			}
			if _, ok := verr.Fields[tt.field]; !ok {
				t.Errorf("esperava erro no campo %q, campos: %v", tt.field, verr.Fields)
			}
		})
	}
}

func TestNewUserInput_Validate_ReportsAllFields(t *testing.T) {
	in := NewUserInput{}
	err := in.Validate()

	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("esperava ValidationError, veio %v", err)
	}
	for _, f := range []string{"name", "email", "password", "gender", "category"} {
		if _, ok := verr.Fields[f]; !ok {
			t.Errorf("faltou erro no campo %q", f)
		}
	}
}

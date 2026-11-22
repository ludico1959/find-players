package domain

import "time"

// Recuperação de senha: o usuário pede um código, recebe por email e o usa para definir
// uma senha nova. O código é curto (fácil de digitar no celular), por isso vale pouco
// tempo e aceita poucas tentativas.
const (
	ResetCodeDigits     = 6
	ResetCodeTTL        = 15 * time.Minute
	ResetMaxAttempts    = 5
	ResetResendCooldown = time.Minute
)

// PasswordReset é um pedido de recuperação de senha. Só o hash do código é guardado.
type PasswordReset struct {
	UserID    string
	CodeHash  string
	Attempts  int
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Expired informa se o código já venceu.
func (p PasswordReset) Expired(now time.Time) bool { return !now.Before(p.ExpiresAt) }

// RecentlySent informa se um código foi enviado há pouco (evita encher a caixa de entrada).
func (p PasswordReset) RecentlySent(now time.Time) bool {
	return now.Sub(p.CreatedAt) < ResetResendCooldown
}

// ValidResetCodeFormat confere se o código tem exatamente ResetCodeDigits dígitos.
func ValidResetCodeFormat(code string) bool {
	if len(code) != ResetCodeDigits {
		return false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Email é uma mensagem de email em texto simples.
type Email struct {
	To      string
	Subject string
	Body    string
}

// PasswordResetEmail monta o email com o código de recuperação.
func PasswordResetEmail(u User, code string) Email {
	return Email{
		To:      u.Email,
		Subject: "Find Players: código para redefinir sua senha",
		Body: "Olá, " + u.Name + "!\n\n" +
			"Seu código para redefinir a senha é: " + code + "\n\n" +
			"Ele vale por 15 minutos. Se você não pediu a troca, ignore este email:\n" +
			"sua senha continua a mesma.\n\n" +
			"Equipe Find Players\n",
	}
}

package mail

import "find-players/internal/ports"

// Garantia em tempo de compilação de que os adaptadores implementam a porta.
var (
	_ ports.Mailer = (*SMTPMailer)(nil)
	_ ports.Mailer = (*LogMailer)(nil)
)

package security

import "find-players/internal/ports"

// Garantia em tempo de compilação de que os adaptadores implementam as portas.
var (
	_ ports.PasswordHasher = (*BcryptHasher)(nil)
	_ ports.TokenIssuer    = (*JWTIssuer)(nil)
)

package app

import "find-players/internal/ports"

// Garantia em tempo de compilação de que os serviços implementam as portas de entrada
// (usadas pelos adaptadores HTTP/WebSocket) e de saída (consumidor de mudanças).
var (
	_ ports.AuthUseCases      = (*AuthService)(nil)
	_ ports.AccountUseCases   = (*AccountService)(nil)
	_ ports.EventUseCases     = (*EventService)(nil)
	_ ports.VenueUseCases     = (*EventService)(nil)
	_ ports.PushTokenUseCases = (*PushTokenService)(nil)
	_ ports.ChangeHandler     = (*PushNotifier)(nil)
)

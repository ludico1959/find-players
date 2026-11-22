package postgres

import "find-players/internal/ports"

// Garantia em tempo de compilação de que os adaptadores implementam as portas.
var (
	_ ports.UserRepository          = (*UserRepository)(nil)
	_ ports.EventRepository         = (*EventRepository)(nil)
	_ ports.PushTokenRepository     = (*PushTokenRepository)(nil)
	_ ports.PasswordResetRepository = (*PasswordResetRepository)(nil)
	_ ports.VenueRepository         = (*VenueRepository)(nil)
)

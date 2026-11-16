package push

import "find-players/internal/ports"

// Garantia em tempo de compilação de que os adaptadores implementam a porta.
var (
	_ ports.PushSender = (*ExpoSender)(nil)
	_ ports.PushSender = (*LogSender)(nil)
)

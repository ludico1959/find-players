package dispatch

import "find-players/internal/ports"

// Garantia em tempo de compilação de que o adaptador implementa a porta.
var _ ports.ChangePublisher = (*AsyncPublisher)(nil)

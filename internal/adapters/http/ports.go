package http

import "find-players/internal/ports"

// Garantia em tempo de compilação: o Hub recebe as mudanças de eventos como os demais consumidores.
var _ ports.ChangeHandler = (*Hub)(nil)

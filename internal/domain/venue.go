package domain

import "regexp"

// Venue é um local pré-cadastrado onde os jogos podem acontecer. Os eventos só podem usar
// locais desta lista (cadastrada por migração), o que garante que o lugar é conhecido.
type Venue struct {
	ID           string // identificador legível e estável, ex.: "arena-centro"
	Name         string
	Address      string
	Neighborhood string
	City         string
	// Active: locais desativados não aceitam eventos novos; os existentes continuam.
	Active bool
}

// Mensagens de erro do campo venue_id.
const (
	VenueNotFoundMsg = "local não cadastrado; escolha um da lista (GET /venues)"
	VenueInactiveMsg = "local desativado; escolha outro da lista (GET /venues)"
)

var venueIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidVenueID confere o formato do identificador (letras minúsculas, números e hífens).
func ValidVenueID(id string) bool {
	return len(id) <= 64 && venueIDPattern.MatchString(id)
}

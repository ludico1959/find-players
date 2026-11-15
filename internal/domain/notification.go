package domain

import (
	"strings"
)

// ChangeType identifica o que aconteceu com um evento.
type ChangeType string

const (
	ChangeEventCreated   ChangeType = "event_created"
	ChangeEventUpdated   ChangeType = "event_updated"
	ChangeEventCancelled ChangeType = "event_cancelled"
	ChangePlayerJoined   ChangeType = "player_joined"
	ChangePlayerLeft     ChangeType = "player_left"
	// O organizador removeu um jogador (Target).
	ChangePlayerRemoved ChangeType = "player_removed"
	// Abriu vaga e o jogador (Actor) saiu da lista de espera para o jogo.
	ChangeWaitlistPromoted ChangeType = "waitlist_promoted"
	// Entrada/saída da lista de espera: só atualizam contadores (WebSocket), sem push.
	ChangeWaitlistJoined ChangeType = "waitlist_joined"
	ChangeWaitlistLeft   ChangeType = "waitlist_left"
)

// EventChange é publicado após uma alteração confirmada no banco. Consumidores
// (push, WebSocket, ...) decidem o que fazer com ele.
type EventChange struct {
	Type      ChangeType
	Event     Event // estado do evento após a alteração
	ActorID   string
	ActorName string
	// Jogador afetado pela ação de outro (ex.: removido pelo organizador).
	TargetID   string
	TargetName string
}

// PushMessage é uma notificação para um dispositivo.
type PushMessage struct {
	To    string
	Title string
	Body  string
	Data  map[string]string
}

// Audience descreve os jogadores elegíveis para um evento (usado para avisar sobre jogos novos).
type Audience struct {
	Genders       []Gender
	Categories    []Category
	ExcludeUserID string
}

// Audience retorna quem pode jogar neste evento, sem o criador.
func (e Event) Audience() Audience {
	a := Audience{Categories: e.Category.AllowedPlayers(), ExcludeUserID: e.CreatorID}
	for _, g := range []Gender{GenderMasculino, GenderFeminino} {
		if e.Gender.Allows(g) {
			a.Genders = append(a.Genders, g)
		}
	}
	return a
}

const pushTokenMaxLength = 255

// IsExpoPushToken valida o formato do token gerado pelo Expo no aparelho,
// ex.: ExponentPushToken[xxxxxxxxxxxxxxxxxxxxxx].
func IsExpoPushToken(t string) bool {
	if len(t) > pushTokenMaxLength || !strings.HasSuffix(t, "]") {
		return false
	}
	for _, prefix := range []string{"ExponentPushToken[", "ExpoPushToken["} {
		if strings.HasPrefix(t, prefix) && len(t) > len(prefix)+1 {
			return true
		}
	}
	return false
}

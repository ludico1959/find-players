package push

import (
	"strings"

	"find-players/internal/domain"
)

const tokenMaxLength = 255

// ValidExpoToken valida o formato do token gerado pelo Expo no aparelho,
// ex.: ExponentPushToken[xxxxxxxxxxxxxxxxxxxxxx].
func ValidExpoToken(t string) bool {
	if len(t) > tokenMaxLength || !strings.HasSuffix(t, "]") || domain.HasControlChars(t, false) {
		return false
	}
	for _, prefix := range []string{"ExponentPushToken[", "ExpoPushToken["} {
		if strings.HasPrefix(t, prefix) && len(t) > len(prefix)+1 {
			return true
		}
	}
	return false
}

// ValidToken implementa ports.PushSender.
func (s *ExpoSender) ValidToken(t string) bool { return ValidExpoToken(t) }

// ValidToken implementa ports.PushSender. O LogSender simula o Expo: aceita os
// mesmos tokens, para que o app se comporte igual com PUSH_DRIVER=log.
func (s *LogSender) ValidToken(t string) bool { return ValidExpoToken(t) }

package push

import (
	"strings"
	"testing"
)

func TestValidExpoToken(t *testing.T) {
	valid := []string{"ExponentPushToken[abc123]", "ExpoPushToken[xyz]"}
	invalid := []string{"", "abc", "ExponentPushToken[]", "ExponentPushToken[abc", "FakeToken[abc]",
		"ExponentPushToken[" + strings.Repeat("a", 300) + "]", "ExponentPushToken[ab\x00c]"}
	for _, tok := range valid {
		if !ValidExpoToken(tok) {
			t.Errorf("%q deveria ser válido", tok)
		}
	}
	for _, tok := range invalid {
		if ValidExpoToken(tok) {
			t.Errorf("%q deveria ser inválido", tok)
		}
	}
}

package app

import (
	"context"
	"errors"
	"testing"

	"find-players/internal/domain"
)

// O formato do token é decidido pelo adaptador de push (porta PushSender), não pela aplicação.
func TestPushTokenService_ValidatesWithSender(t *testing.T) {
	svc := NewPushTokenService(&fakePushTokens{}, &fakeSender{}) // fakeSender aceita "tok-*"
	ctx := context.Background()

	if err := svc.Register(ctx, "u1", "  tok-abc  "); err != nil {
		t.Fatalf("token válido para o sender: %v", err)
	}
	var verr *domain.ValidationError
	for _, tok := range []string{"ExponentPushToken[abc]", "", "xyz"} {
		if err := svc.Register(ctx, "u1", tok); !errors.As(err, &verr) {
			t.Errorf("%q: esperava erro de validação, veio %v", tok, err)
		}
		if err := svc.Unregister(ctx, "u1", tok); !errors.As(err, &verr) {
			t.Errorf("unregister %q: esperava erro de validação, veio %v", tok, err)
		}
	}
}

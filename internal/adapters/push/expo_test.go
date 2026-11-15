package push

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"find-players/internal/domain"
)

// fakeExpo simula a Expo Push API: tokens contendo "dead" retornam DeviceNotRegistered.
func fakeExpo(t *testing.T) (*httptest.Server, *[]int, *[]string) {
	var mu sync.Mutex
	var batchSizes []int
	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msgs []expoMessage
		if err := json.NewDecoder(r.Body).Decode(&msgs); err != nil {
			t.Errorf("payload inválido: %v", err)
		}
		mu.Lock()
		batchSizes = append(batchSizes, len(msgs))
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()

		var data []string
		for _, m := range msgs {
			if strings.Contains(m.To, "dead") {
				data = append(data, `{"status":"error","message":"not registered","details":{"error":"DeviceNotRegistered"}}`)
			} else {
				data = append(data, `{"status":"ok","id":"ticket"}`)
			}
		}
		fmt.Fprintf(w, `{"data":[%s]}`, strings.Join(data, ","))
	}))
	t.Cleanup(srv.Close)
	return srv, &batchSizes, &auths
}

func TestExpoSender_BatchesAndInvalidTokens(t *testing.T) {
	srv, sizes, auths := fakeExpo(t)
	s := NewExpoSender(srv.URL, "secret")

	var msgs []domain.PushMessage
	for i := range 250 {
		to := fmt.Sprintf("ExponentPushToken[ok-%d]", i)
		if i == 5 || i == 180 {
			to = fmt.Sprintf("ExponentPushToken[dead-%d]", i)
		}
		msgs = append(msgs, domain.PushMessage{To: to, Title: "t", Body: "b"})
	}

	invalid, err := s.Send(context.Background(), msgs)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(*sizes) != "[100 100 50]" {
		t.Errorf("lotes: %v", *sizes)
	}
	if fmt.Sprint(invalid) != "[ExponentPushToken[dead-5] ExponentPushToken[dead-180]]" {
		t.Errorf("inválidos: %v", invalid)
	}
	if (*auths)[0] != "Bearer secret" {
		t.Errorf("header Authorization: %q", (*auths)[0])
	}
}

func TestExpoSender_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"errors":[{"code":"VALIDATION_ERROR","message":"bad"}]}`)
	}))
	defer srv.Close()

	_, err := NewExpoSender(srv.URL, "").Send(context.Background(), []domain.PushMessage{{To: "ExponentPushToken[x]"}})
	if err == nil || !strings.Contains(err.Error(), "VALIDATION_ERROR") {
		t.Fatalf("esperava erro com o código da Expo, veio %v", err)
	}
}

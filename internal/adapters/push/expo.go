// Package push contém os adapters de envio de notificações push.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"find-players/internal/domain"
)

const (
	DefaultExpoURL = "https://exp.host/--/api/v2/push/send"
	expoBatchSize  = 100 // limite de mensagens por requisição da API do Expo
)

// ExpoSender envia notificações pela Expo Push API.
// Docs: https://docs.expo.dev/push-notifications/sending-notifications/
type ExpoSender struct {
	url         string
	accessToken string // opcional: necessário só se "enhanced push security" estiver ativo no projeto Expo
	client      *http.Client
}

func NewExpoSender(url, accessToken string) *ExpoSender {
	if url == "" {
		url = DefaultExpoURL
	}
	return &ExpoSender{url: url, accessToken: accessToken, client: &http.Client{Timeout: 15 * time.Second}}
}

type expoMessage struct {
	To    string            `json:"to"`
	Title string            `json:"title"`
	Body  string            `json:"body"`
	Data  map[string]string `json:"data,omitempty"`
	Sound string            `json:"sound"`
}

type expoResponse struct {
	Data []struct {
		Status  string `json:"status"` // "ok" ou "error"
		Message string `json:"message"`
		Details struct {
			Error string `json:"error"` // ex.: "DeviceNotRegistered"
		} `json:"details"`
	} `json:"data"`
	Errors []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// Send envia em lotes de 100. Tokens com DeviceNotRegistered são devolvidos como inválidos.
// Em caso de erro em um lote, os demais lotes ainda são enviados.
func (s *ExpoSender) Send(ctx context.Context, msgs []domain.PushMessage) ([]string, error) {
	var invalid []string
	var firstErr error
	for start := 0; start < len(msgs); start += expoBatchSize {
		batch := msgs[start:min(start+expoBatchSize, len(msgs))]
		bad, err := s.sendBatch(ctx, batch)
		invalid = append(invalid, bad...)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return invalid, firstErr
}

func (s *ExpoSender) sendBatch(ctx context.Context, batch []domain.PushMessage) ([]string, error) {
	payload := make([]expoMessage, len(batch))
	for i, m := range batch {
		payload[i] = expoMessage{To: m.To, Title: m.Title, Body: m.Body, Data: m.Data, Sound: "default"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if s.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.accessToken)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("expo push: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var res expoResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("expo push: status %d, resposta inválida: %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || len(res.Errors) > 0 {
		msg := ""
		if len(res.Errors) > 0 {
			msg = res.Errors[0].Code + ": " + res.Errors[0].Message
		}
		return nil, fmt.Errorf("expo push: status %d %s", resp.StatusCode, msg)
	}

	// A resposta vem na mesma ordem das mensagens enviadas.
	var invalid []string
	var firstErr error
	for i, t := range res.Data {
		if i >= len(batch) || t.Status != "error" {
			continue
		}
		if t.Details.Error == "DeviceNotRegistered" {
			invalid = append(invalid, batch[i].To)
		} else if firstErr == nil {
			firstErr = fmt.Errorf("expo push: %s: %s", t.Details.Error, t.Message)
		}
	}
	return invalid, firstErr
}

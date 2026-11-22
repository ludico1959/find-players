package mail

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"find-players/internal/domain"
)

// fakeSMTP é um servidor SMTP mínimo (sem TLS nem autenticação) que guarda a mensagem recebida.
func fakeSMTP(t *testing.T) (port int, got <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	ch := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r, w := bufio.NewReader(conn), conn
		say := func(s string) { _, _ = io.WriteString(w, s+"\r\n") }
		say("220 fake ESMTP")
		var data strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				say("250 fake")
			case strings.HasPrefix(cmd, "MAIL FROM"), strings.HasPrefix(cmd, "RCPT TO"):
				data.WriteString(strings.TrimSpace(line) + "\n")
				say("250 ok")
			case cmd == "DATA":
				say("354 go")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					data.WriteString(l)
				}
				say("250 queued")
			case cmd == "QUIT":
				say("221 bye")
				ch <- data.String()
				return
			default:
				say("502 unknown")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, ch
}

func TestSMTPMailer_Send(t *testing.T) {
	port, got := fakeSMTP(t)
	m, err := NewSMTPMailer("127.0.0.1", port, "", "", "Find Players <nao-responda@findplayers.app>")
	if err != nil {
		t.Fatal(err)
	}
	msg := domain.PasswordResetEmail(domain.User{Name: "João", Email: "joao@example.com"}, "042517")
	if err := m.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}

	var raw string
	select {
	case raw = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("servidor não recebeu a mensagem")
	}
	if !strings.Contains(raw, "MAIL FROM:<nao-responda@findplayers.app>") || !strings.Contains(raw, "RCPT TO:<joao@example.com>") {
		t.Errorf("envelope inesperado:\n%s", raw)
	}
	parsed, err := mail.ReadMessage(strings.NewReader(raw[strings.Index(raw, "From:"):]))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if subject != msg.Subject {
		t.Errorf("assunto: %q", subject)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	if !strings.Contains(string(body), "Olá, João!") || !strings.Contains(string(body), "042517") {
		t.Errorf("corpo (acentos em UTF-8 e código):\n%s", body)
	}
}

func TestSMTPMailer_RejectsHeaderInjection(t *testing.T) {
	m, _ := NewSMTPMailer("127.0.0.1", 1, "", "", "a@b.com")
	for _, msg := range []domain.Email{
		{To: "vitima@example.com\r\nBcc: todos@example.com", Subject: "x"},
		{To: "vitima@example.com", Subject: "x\r\nBcc: todos@example.com"},
		{To: "não é email", Subject: "x"},
	} {
		if _, err := m.build(msg, time.Now()); err == nil {
			t.Errorf("deveria recusar %q / %q", msg.To, msg.Subject)
		}
	}
}

func TestSMTPMailer_ConnectionErrorIsReported(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // porta fechada
	m, _ := NewSMTPMailer("127.0.0.1", port, "", "", "a@b.com")
	err := m.Send(context.Background(), domain.Email{To: "x@example.com", Subject: "s", Body: "b"})
	if err == nil || !strings.Contains(err.Error(), "conectar") {
		t.Errorf("esperava erro de conexão, veio %v", err)
	}
}

func TestNewSMTPMailer_InvalidFrom(t *testing.T) {
	if _, err := NewSMTPMailer("h", 587, "", "", "sem arroba"); err == nil {
		t.Error("SMTP_FROM inválido deveria falhar na inicialização")
	}
}

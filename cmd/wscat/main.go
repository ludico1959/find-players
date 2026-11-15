// wscat conecta no WebSocket da API e imprime as mudanças recebidas.
// Útil para testes e demonstrações do tempo real.
//
//	go run ./cmd/wscat -token <jwt> [-url ws://localhost:8080/ws] [-events id1,id2] [-for 30s]
//
// Sem -events, assina todos os eventos.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func main() {
	url := flag.String("url", "ws://localhost:8080/ws", "endereço do WebSocket")
	token := flag.String("token", "", "JWT do usuário")
	events := flag.String("events", "", "IDs de eventos separados por vírgula (vazio = todos)")
	duration := flag.Duration("for", 0, "encerra após esse tempo (0 = até Ctrl+C)")
	flag.Parse()
	if *token == "" {
		fmt.Fprintln(os.Stderr, "-token é obrigatório")
		os.Exit(2)
	}

	ctx := context.Background()
	if *duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}

	conn, _, err := websocket.Dial(ctx, *url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + *token}},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro ao conectar:", err)
		os.Exit(1)
	}
	defer conn.CloseNow()

	sub := map[string]any{"type": "subscribe", "all": true}
	if *events != "" {
		sub = map[string]any{"type": "subscribe", "event_ids": strings.Split(*events, ",")}
	}
	b, _ := json.Marshal(sub)
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		fmt.Fprintln(os.Stderr, "erro ao assinar:", err)
		os.Exit(1)
	}

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			if ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "conexão encerrada:", err)
			}
			return
		}
		fmt.Printf("%s %s\n", time.Now().Format("15:04:05"), data)
	}
}

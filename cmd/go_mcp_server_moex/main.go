package main

import (
	"flag"
	"log"

	"go_mcp_server_moex/internal/moex"
	moexserver "go_mcp_server_moex/internal/server"
)

func main() {
	var (
		transport string
		addr      string
	)

	flag.StringVar(&transport, "t", "stdio", "Тип транспорта (stdio, http или sse)")
	flag.StringVar(&transport, "transport", "stdio", "Тип транспорта (stdio, http или sse)")
	flag.StringVar(&addr, "addr", ":8080", "HTTP-адрес прослушивания")
	flag.Parse()

	srv, err := moexserver.New(moexserver.Config{Client: moex.NewClient()})
	if err != nil {
		log.Fatalf("create server: %v", err)
	}

	switch transport {
	case "stdio":
		if err := srv.ServeStdio(); err != nil {
			log.Fatalf("ошибка сервера stdio: %v", err)
		}
	case "http":
		httpServer := srv.ServeHTTP()
		log.Printf("HTTP-сервер слушает %s", addr)
		if err := httpServer.Start(addr); err != nil {
			log.Fatalf("ошибка HTTP-сервера: %v", err)
		}
	case "sse":
		sseServer := srv.ServeSSE()
		log.Printf("SSE-сервер слушает %s (эндпоинты: /sse, /message)", addr)
		if err := sseServer.Start(addr); err != nil {
			log.Fatalf("ошибка SSE-сервера: %v", err)
		}
	default:
		log.Fatalf("неподдерживаемый транспорт: %s", transport)
	}
}

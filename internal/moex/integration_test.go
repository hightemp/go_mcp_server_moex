package moex_test

import (
	"context"
	"os"
	"testing"

	"go_mcp_server_moex/internal/moex"
)

// Интеграционный тест против реального MOEX ISS:
// проверяет, что параметр limit уважается и число строк ровно равно limit.
// По умолчанию пропускается. Чтобы запустить:
//
//	MOEX_ISS_INTEGRATION=1 go test ./internal/moex -run TestISS_ListSecurities_LimitRespected -v
func TestISS_ListSecurities_LimitRespected(t *testing.T) {
	if os.Getenv("MOEX_ISS_INTEGRATION") != "1" {
		t.Skip("установите MOEX_ISS_INTEGRATION=1 для запуска интеграционного теста (обращение к реальному iss.moex.com)")
	}

	client := moex.NewClient() // базовый URL по умолчанию: https://iss.moex.com/iss
	first := 3
	resp, err := client.ListSecurities(context.Background(), "stock", "shares", &moex.ListSecuritiesOptions{
		RequestOptions: moex.RequestOptions{Lang: "ru"},
		First:          &first,
	})
	if err != nil {
		t.Fatalf("ListSecurities error: %v", err)
	}
	got := len(resp.Securities.Data)
	if got != first {
		t.Fatalf("ожидали ровно %d строк в таблице securities, получили %d", first, got)
	}
}

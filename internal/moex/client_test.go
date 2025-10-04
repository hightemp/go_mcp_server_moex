package moex_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_mcp_server_moex/internal/moex"
)

func TestListEngines(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/engines.json" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("lang"); got != "en" {
			t.Fatalf("expected lang=en, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"engines":{"columns":["id","name"],"data":[[1,"stock"]]}}`))
	}))
	t.Cleanup(ts.Close)

	client := moex.NewClient(moex.WithBaseURL(ts.URL))
	table, err := client.ListEngines(context.Background(), &moex.ListEnginesOptions{
		RequestOptions: moex.RequestOptions{Lang: "en"},
	})
	if err != nil {
		t.Fatalf("ListEngines error: %v", err)
	}
	if table.Name != "engines" {
		t.Fatalf("unexpected table name: %s", table.Name)
	}
	records, err := table.Records()
	if err != nil {
		t.Fatalf("Records error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0]["name"] != "stock" {
		t.Fatalf("unexpected record: %+v", records[0])
	}
}

func TestListMarkets(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/engines/stock/markets.json" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"markets":{"columns":["id","NAME"],"data":[[1,"shares"]]}}`))
	}))
	t.Cleanup(ts.Close)

	client := moex.NewClient(moex.WithBaseURL(ts.URL))
	table, err := client.ListMarkets(context.Background(), "stock", nil)
	if err != nil {
		t.Fatalf("ListMarkets error: %v", err)
	}
	if table.Name != "markets" {
		t.Fatalf("unexpected table name: %s", table.Name)
	}
	if len(table.Data) != 1 || table.Data[0][1] != "shares" {
		t.Fatalf("unexpected data: %+v", table.Data)
	}
}

func TestListBoards(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/engines/stock/markets/shares/boards.json" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"boards":{"columns":["boardid","title"],"data":[["TQBR","Акции"]]}}`))
	}))
	t.Cleanup(ts.Close)

	client := moex.NewClient(moex.WithBaseURL(ts.URL))
	table, err := client.ListBoards(context.Background(), "stock", "shares", nil)
	if err != nil {
		t.Fatalf("ListBoards error: %v", err)
	}
	if table.Name != "boards" {
		t.Fatalf("unexpected table name: %s", table.Name)
	}
	if len(table.Data) != 1 || table.Data[0][0] != "TQBR" {
		t.Fatalf("unexpected data: %+v", table.Data)
	}
}

func TestListSecurities(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/engines/stock/markets/shares/securities.json" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("boardid") != "TQBR" {
			t.Fatalf("expected boardid=TQBR, got %s", query.Get("boardid"))
		}
		if query.Get("q") != "GAZP" {
			t.Fatalf("expected q=GAZP, got %s", query.Get("q"))
		}
		if query.Get("lang") != "ru" {
			t.Fatalf("expected lang=ru, got %s", query.Get("lang"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
            "securities":{"columns":["SECID","SHORTNAME"],"data":[["GAZP","Газпром"]]},
            "marketdata":{"columns":["SECID","LAST"],"data":[["GAZP",123.45]]},
            "dataversion":{"columns":["data_version"],"data":[[1]]}
        }`))
	}))
	t.Cleanup(ts.Close)

	client := moex.NewClient(moex.WithBaseURL(ts.URL))
	resp, err := client.ListSecurities(context.Background(), "stock", "shares", &moex.ListSecuritiesOptions{
		RequestOptions: moex.RequestOptions{Lang: "ru"},
		Board:          "TQBR",
		Query:          "GAZP",
	})
	if err != nil {
		t.Fatalf("ListSecurities error: %v", err)
	}
	if resp.Securities.Name != "securities" {
		t.Fatalf("unexpected securities table name: %s", resp.Securities.Name)
	}
	if resp.MarketData == nil || (*resp.MarketData).Name != "marketdata" {
		t.Fatalf("expected marketdata table")
	}
	if resp.Dataversion == nil {
		t.Fatalf("expected dataversion table")
	}
	if resp.MarketDataYields != nil {
		t.Fatalf("expected no marketdata_yields table")
	}
}

func TestGetSecurityHistory(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/history/engines/stock/markets/shares/securities/GAZP.json" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("boardid") != "TQBR" {
			t.Fatalf("expected boardid=TQBR, got %s", query.Get("boardid"))
		}
		if query.Get("from") != "2024-01-01" {
			t.Fatalf("expected from=2024-01-01, got %s", query.Get("from"))
		}
		if query.Get("till") != "2024-01-31" {
			t.Fatalf("expected till=2024-01-31, got %s", query.Get("till"))
		}
		if query.Get("limit") != "100" {
			t.Fatalf("expected limit=100, got %s", query.Get("limit"))
		}
		if query.Get("start") != "5" {
			t.Fatalf("expected start=5, got %s", query.Get("start"))
		}
		if query.Get("lang") != "en" {
			t.Fatalf("expected lang=en, got %s", query.Get("lang"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
            "history":{"columns":["TRADEDATE","CLOSE"],"data":[["2024-01-02",150.0]]},
            "history.cursor":{"columns":["INDEX"],"data":[[1]]}
        }`))
	}))
	t.Cleanup(ts.Close)

	client := moex.NewClient(moex.WithBaseURL(ts.URL))
	limit := 100
	start := 5
	resp, err := client.GetSecurityHistory(context.Background(), "stock", "shares", "GAZP", &moex.HistoryOptions{
		RequestOptions: moex.RequestOptions{Lang: "en"},
		Board:          "TQBR",
		From:           "2024-01-01",
		Till:           "2024-01-31",
		Limit:          &limit,
		Start:          &start,
	})
	if err != nil {
		t.Fatalf("GetSecurityHistory error: %v", err)
	}
	if resp.History.Name != "history" {
		t.Fatalf("unexpected history table name: %s", resp.History.Name)
	}
	if resp.Cursor.Name != "history.cursor" {
		t.Fatalf("unexpected cursor table name: %s", resp.Cursor.Name)
	}
}

func TestListMarketsMissingEngine(t *testing.T) {
	client := moex.NewClient()
	if _, err := client.ListMarkets(context.Background(), "", nil); err == nil {
		t.Fatalf("expected error for empty engine")
	}
}

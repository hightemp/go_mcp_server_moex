package moexserver

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"go_mcp_server_moex/internal/moex"
)

type stubClient struct {
	listEnginesFunc        func(ctx context.Context, opts *moex.ListEnginesOptions) (moex.Table, error)
	listMarketsFunc        func(ctx context.Context, engine string, opts *moex.ListMarketsOptions) (moex.Table, error)
	listBoardsFunc         func(ctx context.Context, engine, market string, opts *moex.ListBoardsOptions) (moex.Table, error)
	listSecuritiesFunc     func(ctx context.Context, engine, market string, opts *moex.ListSecuritiesOptions) (moex.SecuritiesResponse, error)
	getSecurityHistoryFunc func(ctx context.Context, engine, market, security string, opts *moex.HistoryOptions) (moex.HistoryResponse, error)
}

func (s *stubClient) ListEngines(ctx context.Context, opts *moex.ListEnginesOptions) (moex.Table, error) {
	if s.listEnginesFunc == nil {
		return moex.Table{}, errors.New("not implemented")
	}
	return s.listEnginesFunc(ctx, opts)
}

func (s *stubClient) ListMarkets(ctx context.Context, engine string, opts *moex.ListMarketsOptions) (moex.Table, error) {
	if s.listMarketsFunc == nil {
		return moex.Table{}, errors.New("not implemented")
	}
	return s.listMarketsFunc(ctx, engine, opts)
}

func (s *stubClient) ListBoards(ctx context.Context, engine, market string, opts *moex.ListBoardsOptions) (moex.Table, error) {
	if s.listBoardsFunc == nil {
		return moex.Table{}, errors.New("not implemented")
	}
	return s.listBoardsFunc(ctx, engine, market, opts)
}

func (s *stubClient) ListSecurities(ctx context.Context, engine, market string, opts *moex.ListSecuritiesOptions) (moex.SecuritiesResponse, error) {
	if s.listSecuritiesFunc == nil {
		return moex.SecuritiesResponse{}, errors.New("not implemented")
	}
	return s.listSecuritiesFunc(ctx, engine, market, opts)
}

func (s *stubClient) GetSecurityHistory(ctx context.Context, engine, market, security string, opts *moex.HistoryOptions) (moex.HistoryResponse, error) {
	if s.getSecurityHistoryFunc == nil {
		return moex.HistoryResponse{}, errors.New("not implemented")
	}
	return s.getSecurityHistoryFunc(ctx, engine, market, security, opts)
}

func TestHandleListEnginesUsesContextOptions(t *testing.T) {
	var capturedLang, capturedBase string
	stub := &stubClient{
		listEnginesFunc: func(ctx context.Context, opts *moex.ListEnginesOptions) (moex.Table, error) {
			capturedLang = opts.Lang
			capturedBase = opts.BaseURL
			return moex.Table{Name: "engines"}, nil
		},
	}

	srv, err := New(Config{Client: stub})
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	ctx := withContextConfig(context.Background(), contextConfig{Lang: "de", BaseURL: "http://override"})
	result, err := srv.handleListEngines(ctx, mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("handleListEngines error: %v", err)
	}
	if !result.IsError {
		if capturedLang != "de" || capturedBase != "http://override" {
			t.Fatalf("unexpected options: lang=%s base=%s", capturedLang, capturedBase)
		}
		if table, ok := result.StructuredContent.(moex.Table); !ok || table.Name != "engines" {
			t.Fatalf("unexpected structured content: %#v", result.StructuredContent)
		}
	}
}

func TestHandleListMarketsMissingArgument(t *testing.T) {
	stub := &stubClient{
		listMarketsFunc: func(ctx context.Context, engine string, opts *moex.ListMarketsOptions) (moex.Table, error) {
			t.Fatalf("ListMarkets should not be called")
			return moex.Table{}, nil
		},
	}
	srv, err := New(Config{Client: stub})
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	result, err := srv.handleListMarkets(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{}},
	})
	if err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
	if !result.IsError {
		t.Fatalf("expected error result")
	}
}

func TestHandleListSecuritiesTranslatesArguments(t *testing.T) {
	stub := &stubClient{
		listSecuritiesFunc: func(ctx context.Context, engine, market string, opts *moex.ListSecuritiesOptions) (moex.SecuritiesResponse, error) {
			if engine != "stock" || market != "shares" {
				t.Fatalf("unexpected engine or market: %s %s", engine, market)
			}
			if opts.Board != "TQBR" || opts.Query != "GAZP" {
				t.Fatalf("unexpected options: %+v", opts)
			}
			if opts.First == nil || *opts.First != 10 {
				t.Fatalf("expected first=10, got %+v", opts.First)
			}
			if opts.Lang != "ru" {
				t.Fatalf("expected lang=ru, got %s", opts.Lang)
			}
			return moex.SecuritiesResponse{Securities: moex.Table{Name: "securities"}}, nil
		},
	}

	srv, err := New(Config{Client: stub})
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	ctx := withContextConfig(context.Background(), contextConfig{Lang: "ru"})
	result, err := srv.handleListSecurities(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"engine": "stock",
				"market": "shares",
				"board":  "TQBR",
				"query":  "GAZP",
				"first":  10,
			},
		},
	})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success result")
	}
	if resp, ok := result.StructuredContent.(moex.SecuritiesResponse); !ok || resp.Securities.Name != "securities" {
		t.Fatalf("unexpected structured content: %#v", result.StructuredContent)
	}
}

func TestHandleGetSecurityHistoryError(t *testing.T) {
	stub := &stubClient{
		getSecurityHistoryFunc: func(ctx context.Context, engine, market, security string, opts *moex.HistoryOptions) (moex.HistoryResponse, error) {
			return moex.HistoryResponse{}, errors.New("upstream failure")
		},
	}

	srv, err := New(Config{Client: stub})
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	result, err := srv.handleGetSecurityHistory(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"engine":   "stock",
				"market":   "shares",
				"security": "GAZP",
			},
		},
	})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if !result.IsError {
		t.Fatalf("expected error result")
	}
}

func TestServeSSE(t *testing.T) {
	stub := &stubClient{
		listEnginesFunc: func(ctx context.Context, opts *moex.ListEnginesOptions) (moex.Table, error) {
			return moex.Table{Name: "engines"}, nil
		},
	}

	srv, err := New(Config{Client: stub})
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	sseServer := srv.ServeSSE()
	if sseServer == nil {
		t.Fatalf("ServeSSE returned nil")
	}
}

func TestHTTPContextFunc(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)
	req.Header.Set("X-MOEX-LANG", "en")
	req.Header.Set("X-MOEX-BASE-URL", "http://api")

	ctx := httpContextFunc(context.Background(), req)
	cfg := contextConfigFrom(ctx)
	if cfg.Lang != "en" || cfg.BaseURL != "http://api" {
		t.Fatalf("unexpected context config: %+v", cfg)
	}
}

func TestStdioContextFunc(t *testing.T) {
	t.Setenv("MOEX_LANG", "ru")
	t.Setenv("MOEX_BASE_URL", "http://custom")

	ctx := stdioContextFunc(context.Background())
	cfg := contextConfigFrom(ctx)
	if cfg.Lang != "ru" || cfg.BaseURL != "http://custom" {
		t.Fatalf("unexpected context config: %+v", cfg)
	}
}

func TestSSEContextFunc(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)
	req.Header.Set("X-MOEX-LANG", "de")
	req.Header.Set("X-MOEX-BASE-URL", "http://sse")

	ctx := sseContextFunc(context.Background(), req)
	cfg := contextConfigFrom(ctx)
	if cfg.Lang != "de" || cfg.BaseURL != "http://sse" {
		t.Fatalf("unexpected context config: %+v", cfg)
	}
}

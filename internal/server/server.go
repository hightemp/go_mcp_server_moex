package moexserver

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpsrv "github.com/mark3labs/mcp-go/server"

	"go_mcp_server_moex/internal/moex"
)

type contextKey struct{}

type contextConfig struct {
	Lang    string
	BaseURL string
}

// MOEXClient — интерфейс клиента MOEX ISS, используемый MCP-сервером.
type MOEXClient interface {
	ListEngines(context.Context, *moex.ListEnginesOptions) (moex.Table, error)
	ListMarkets(context.Context, string, *moex.ListMarketsOptions) (moex.Table, error)
	ListBoards(context.Context, string, string, *moex.ListBoardsOptions) (moex.Table, error)
	ListSecurities(context.Context, string, string, *moex.ListSecuritiesOptions) (moex.SecuritiesResponse, error)
	GetSecurityHistory(context.Context, string, string, string, *moex.HistoryOptions) (moex.HistoryResponse, error)
}

// Config — конфигурация создания сервера.
type Config struct {
	Client MOEXClient
}

// Server публикует данные MOEX ISS через инструменты MCP.
type Server struct {
	client MOEXClient
	core   *mcpsrv.MCPServer
}

// New инициализирует новый MCP-сервер, используя переданный клиент MOEX.
func New(cfg Config) (*Server, error) {
	if cfg.Client == nil {
		return nil, fmt.Errorf("требуется клиент MOEX")
	}

	core := mcpsrv.NewMCPServer(
		"moex-mcp",
		"1.0.0",
		mcpsrv.WithToolCapabilities(true),
		mcpsrv.WithInstructions("Доступ к данным MOEX ISS"),
	)

	server := &Server{
		client: cfg.Client,
		core:   core,
	}

	server.registerTools()

	return server, nil
}

// Core возвращает внутренний экземпляр сервера mcp-go.
func (s *Server) Core() *mcpsrv.MCPServer {
	return s.core
}

// ServeHTTP создаёт HTTP-сервер с извлечением контекста.
func (s *Server) ServeHTTP() *mcpsrv.StreamableHTTPServer {
	return mcpsrv.NewStreamableHTTPServer(s.core, mcpsrv.WithHTTPContextFunc(httpContextFunc))
}

// ServeSSE создаёт SSE-сервер с извлечением контекста.
func (s *Server) ServeSSE() *mcpsrv.SSEServer {
	return mcpsrv.NewSSEServer(s.core, mcpsrv.WithSSEContextFunc(sseContextFunc))
}

// ServeStdio запускает транспорт stdio с извлечением контекста.
func (s *Server) ServeStdio() error {
	return mcpsrv.ServeStdio(s.core, mcpsrv.WithStdioContextFunc(stdioContextFunc))
}

func (s *Server) registerTools() {
	s.core.AddTool(
		mcp.NewTool(
			"list_engines",
			mcp.WithDescription("Список торговых движков, доступных на MOEX ISS"),
		),
		s.handleListEngines,
	)

	s.core.AddTool(
		mcp.NewTool(
			"list_markets",
			mcp.WithDescription("Список рынков для указанного движка"),
			mcp.WithString("engine", mcp.Description("Идентификатор движка"), mcp.Required()),
		),
		s.handleListMarkets,
	)

	s.core.AddTool(
		mcp.NewTool(
			"list_boards",
			mcp.WithDescription("Список режимов торгов (boards) для рынка"),
			mcp.WithString("engine", mcp.Description("Идентификатор движка"), mcp.Required()),
			mcp.WithString("market", mcp.Description("Идентификатор рынка"), mcp.Required()),
		),
		s.handleListBoards,
	)

	s.core.AddTool(
		mcp.NewTool(
			"list_securities",
			mcp.WithDescription("Список инструментов для указанного движка и рынка"),
			mcp.WithString("engine", mcp.Description("Идентификатор движка"), mcp.Required()),
			mcp.WithString("market", mcp.Description("Идентификатор рынка"), mcp.Required()),
			// Базовые параметры
			mcp.WithString("board", mcp.Description("Идентификатор режима торгов (boardid)")),
			mcp.WithString("query", mcp.Description("Поисковый запрос (q)")),
			// Расширенные фильтры из /engines/.../markets/.../securities
			mcp.WithString("marketprice_board", mcp.Description("1 — отдавать только главный режим торговли бумаги")),
			mcp.WithString("primary_board", mcp.Description("1 — только главный режим по бумаге")),
			mcp.WithString("index", mcp.Description("1 — только бумаги из базы индекса (только фондовый рынок)")),
			mcp.WithString("security_collection", mcp.Description("Фильтр по коллекции")),
			mcp.WithString("previous_session", mcp.Description("1 — данные предыдущей сессии (forts/options)")),
			// Фильтры-списки
			mcp.WithString("securities", mcp.Description("CSV список тикеров (до 10), например: GAZP,AFLT")),
			mcp.WithString("assets", mcp.Description("CSV список кодов базовых активов (срочный рынок)")),
			mcp.WithString("sectypes", mcp.Description("CSV список типов бумаг (устар. для срочного рынка)")),
			// Сортировка/подборки
			mcp.WithNumber("first", mcp.Description("Отдать n первых строк")),
			mcp.WithString("sort_column", mcp.Description("Поле сортировки")),
			mcp.WithString("sort_order", mcp.Description("Порядок сортировки: asc|desc")),
			mcp.WithString("leaders", mcp.Description("1 — лидеры торгов (futures/options, индексы фондового рынка)")),
			mcp.WithString("nearest", mcp.Description("1 — фьючерсы с ближайшей датой погашения")),
			// Инкрементальные обновления
			mcp.WithNumber("seqnum", mcp.Description("Номер обновления для marketdata (инкрементально)")),
		),
		s.handleListSecurities,
	)

	s.core.AddTool(
		mcp.NewTool(
			"get_security_history",
			mcp.WithDescription("Получить исторические данные по инструменту"),
			mcp.WithString("engine", mcp.Description("Идентификатор движка"), mcp.Required()),
			mcp.WithString("market", mcp.Description("Идентификатор рынка"), mcp.Required()),
			mcp.WithString("security", mcp.Description("Идентификатор инструмента"), mcp.Required()),
			mcp.WithString("board", mcp.Description("Идентификатор режима торгов (boardid)")),
			mcp.WithString("from", mcp.Description("Дата начала (YYYY-MM-DD)")),
			mcp.WithString("till", mcp.Description("Дата окончания (YYYY-MM-DD)")),
			mcp.WithNumber("limit", mcp.Description("Лимит записей на странице")),
			mcp.WithNumber("start", mcp.Description("Смещение (offset)")),
			// Расширенные параметры истории
			mcp.WithString("sort_order", mcp.Description("Порядок сортировки: asc|desc")),
			mcp.WithString("sort_order_desc", mcp.Description("Устаревший параметр: 'DESC' — сортировка по убыванию")),
			mcp.WithNumber("numtrades", mcp.Description("Минимальное количество сделок")),
			mcp.WithString("sort_column", mcp.Description("Поле сортировки (по умолчанию TRADEDATE)")),
			mcp.WithNumber("tradingsession", mcp.Description("Сессия (только фондовый рынок): 0-утро,1-основная,2-вечерняя,3-итого")),
			mcp.WithString("marketprice_board", mcp.Description("1 — только главный режим торговли бумаги")),
		),
		s.handleGetSecurityHistory,
	)
}

func (s *Server) handleListEngines(
	ctx context.Context,
	request mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	table, err := s.client.ListEngines(ctx, &moex.ListEnginesOptions{
		RequestOptions: requestOptionsFromContext(ctx),
	})
	if err != nil {
		return mcp.NewToolResultErrorFromErr("не удалось получить список движков", err), nil
	}
	return mcp.NewToolResultStructuredOnly(table), nil
}

func (s *Server) handleListMarkets(
	ctx context.Context,
	request mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	engine, err := request.RequireString("engine")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр engine", err), nil
	}

	table, err := s.client.ListMarkets(ctx, engine, &moex.ListMarketsOptions{
		RequestOptions: requestOptionsFromContext(ctx),
	})
	if err != nil {
		return mcp.NewToolResultErrorFromErr("не удалось получить список рынков", err), nil
	}
	return mcp.NewToolResultStructuredOnly(table), nil
}

func (s *Server) handleListBoards(
	ctx context.Context,
	request mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	engine, err := request.RequireString("engine")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр engine", err), nil
	}
	market, err := request.RequireString("market")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр market", err), nil
	}

	table, err := s.client.ListBoards(ctx, engine, market, &moex.ListBoardsOptions{
		RequestOptions: requestOptionsFromContext(ctx),
	})
	if err != nil {
		return mcp.NewToolResultErrorFromErr("не удалось получить список режимов торгов", err), nil
	}
	return mcp.NewToolResultStructuredOnly(table), nil
}

func (s *Server) handleListSecurities(
	ctx context.Context,
	request mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	engine, err := request.RequireString("engine")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр engine", err), nil
	}
	market, err := request.RequireString("market")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр market", err), nil
	}

	args := request.GetArguments()
	first, err := optionalInt(args, "first")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр first", err), nil
	}
	seqnum, err := optionalInt(args, "seqnum")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр seqnum", err), nil
	}
	marketPriceBoard, err := optionalBool(args, "marketprice_board")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр marketprice_board", err), nil
	}
	primaryBoard, err := optionalBool(args, "primary_board")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр primary_board", err), nil
	}
	indexOnly, err := optionalBool(args, "index")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр index", err), nil
	}
	prevSession, err := optionalBool(args, "previous_session")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр previous_session", err), nil
	}
	leaders, err := optionalBool(args, "leaders")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр leaders", err), nil
	}
	nearest, err := optionalBool(args, "nearest")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр nearest", err), nil
	}

	// CSV/array параметры
	securities := stringListArg(args, "securities")
	assets := stringListArg(args, "assets")
	sectypes := stringListArg(args, "sectypes")

	response, err := s.client.ListSecurities(ctx, engine, market, &moex.ListSecuritiesOptions{
		RequestOptions:     requestOptionsFromContext(ctx),
		Board:              stringArg(args, "board"),
		Query:              stringArg(args, "query"),
		MarketPriceBoard:   marketPriceBoard,
		PrimaryBoard:       primaryBoard,
		Index:              indexOnly,
		SecurityCollection: stringArg(args, "security_collection"),
		PreviousSession:    prevSession,
		Securities:         securities,
		Assets:             assets,
		SecTypes:           sectypes,
		First:              first,
		SortColumn:         stringArg(args, "sort_column"),
		SortOrder:          stringArg(args, "sort_order"),
		Leaders:            leaders,
		Nearest:            nearest,
		SeqNum:             seqnum,
	})
	if err != nil {
		return mcp.NewToolResultErrorFromErr("не удалось получить список инструментов", err), nil
	}
	return mcp.NewToolResultStructuredOnly(response), nil
}

func (s *Server) handleGetSecurityHistory(
	ctx context.Context,
	request mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	engine, err := request.RequireString("engine")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр engine", err), nil
	}
	market, err := request.RequireString("market")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр market", err), nil
	}
	security, err := request.RequireString("security")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("требуется параметр security", err), nil
	}

	args := request.GetArguments()
	limit, err := optionalInt(args, "limit")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр limit", err), nil
	}
	start, err := optionalInt(args, "start")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр start", err), nil
	}
	numtrades, err := optionalInt(args, "numtrades")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр numtrades", err), nil
	}
	tradingSession, err := optionalInt(args, "tradingsession")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр tradingsession", err), nil
	}
	sortOrderDesc, err := optionalBool(args, "sort_order_desc")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр sort_order_desc", err), nil
	}
	marketPriceBoard, err := optionalBool(args, "marketprice_board")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("некорректный параметр marketprice_board", err), nil
	}

	response, err := s.client.GetSecurityHistory(ctx, engine, market, security, &moex.HistoryOptions{
		RequestOptions:   requestOptionsFromContext(ctx),
		Board:            stringArg(args, "board"),
		From:             stringArg(args, "from"),
		Till:             stringArg(args, "till"),
		Limit:            limit,
		Start:            start,
		SortOrder:        stringArg(args, "sort_order"),
		SortOrderDesc:    sortOrderDesc,
		NumTrades:        numtrades,
		SortColumn:       stringArg(args, "sort_column"),
		TradingSession:   tradingSession,
		MarketPriceBoard: marketPriceBoard,
	})
	if err != nil {
		return mcp.NewToolResultErrorFromErr("не удалось получить исторические данные по инструменту", err), nil
	}
	return mcp.NewToolResultStructuredOnly(response), nil
}

func requestOptionsFromContext(ctx context.Context) moex.RequestOptions {
	cfg := contextConfigFrom(ctx)
	return moex.RequestOptions{
		Lang:    cfg.Lang,
		BaseURL: cfg.BaseURL,
	}
}

func contextConfigFrom(ctx context.Context) contextConfig {
	if cfg, ok := ctx.Value(contextKey{}).(contextConfig); ok {
		return cfg
	}
	return contextConfig{}
}

func withContextConfig(ctx context.Context, cfg contextConfig) context.Context {
	existing := contextConfigFrom(ctx)
	if cfg.Lang == "" {
		cfg.Lang = existing.Lang
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = existing.BaseURL
	}
	if cfg == existing {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, cfg)
}

func configFromHeaders(r *http.Request) contextConfig {
	return contextConfig{
		Lang:    strings.TrimSpace(r.Header.Get("X-MOEX-LANG")),
		BaseURL: strings.TrimSpace(r.Header.Get("X-MOEX-BASE-URL")),
	}
}

func httpContextFunc(ctx context.Context, r *http.Request) context.Context {
	return withContextConfig(ctx, configFromHeaders(r))
}

func sseContextFunc(ctx context.Context, r *http.Request) context.Context {
	return withContextConfig(ctx, configFromHeaders(r))
}

func stdioContextFunc(ctx context.Context) context.Context {
	cfg := contextConfig{
		Lang:    strings.TrimSpace(os.Getenv("MOEX_LANG")),
		BaseURL: strings.TrimSpace(os.Getenv("MOEX_BASE_URL")),
	}
	return withContextConfig(ctx, cfg)
}

func optionalInt(args map[string]any, key string) (*int, error) {
	if args == nil {
		return nil, nil
	}
	raw, ok := args[key]
	if !ok {
		return nil, nil
	}
	switch v := raw.(type) {
	case float64:
		value := int(v)
		return &value, nil
	case int:
		value := v
		return &value, nil
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, nil
		}
		parsed, err := strconv.Atoi(v)
		if err != nil {
			return nil, err
		}
		return &parsed, nil
	default:
		return nil, fmt.Errorf("unsupported type %T for %s", raw, key)
	}
}

func stringArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	if raw, ok := args[key]; ok {
		if str, ok := raw.(string); ok {
			return str
		}
	}
	return ""
}

// optionalBool парсит булев параметр из аргументов инструмента.
// Поддерживаются типы: bool, number (0/1), string ("1","0","true","false","yes","no","on","off","DESC").
func optionalBool(args map[string]any, key string) (*bool, error) {
	if args == nil {
		return nil, nil
	}
	raw, ok := args[key]
	if !ok {
		return nil, nil
	}
	switch v := raw.(type) {
	case bool:
		val := v
		return &val, nil
	case float64:
		val := v != 0
		return &val, nil
	case int:
		val := v != 0
		return &val, nil
	case string:
		s := strings.TrimSpace(strings.ToLower(v))
		if s == "" {
			return nil, nil
		}
		switch s {
		case "1", "true", "yes", "y", "on", "desc":
			val := true
			return &val, nil
		case "0", "false", "no", "n", "off":
			val := false
			return &val, nil
		default:
			return nil, fmt.Errorf("unsupported bool value %q for %s", v, key)
		}
	default:
		return nil, fmt.Errorf("unsupported type %T for %s", raw, key)
	}
}

// stringListArg парсит список строк из CSV-строки или массива.
func stringListArg(args map[string]any, key string) []string {
	if args == nil {
		return nil
	}
	raw, ok := args[key]
	if !ok {
		return nil
	}
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		parts := strings.Split(s, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, s := range v {
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if item == nil {
				continue
			}
			out = append(out, strings.TrimSpace(fmt.Sprint(item)))
		}
		return out
	default:
		return nil
	}
}

package moex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://iss.moex.com/iss"
	defaultTimeout = 10 * time.Second
)

var (
	// ErrTableNotFound — ожидаемая таблица отсутствует в ответе ISS.
	ErrTableNotFound = errors.New("таблица не найдена")
)

type rawTable struct {
	Columns []string `json:"columns"`
	Data    [][]any  `json:"data"`
}

// ClientOption — функция-опция для конфигурации клиента.
type ClientOption func(*Client)

// Client — HTTP‑клиент для работы с API MOEX ISS.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient создаёт новый клиент.
func NewClient(opts ...ClientOption) *Client {
	client := &Client{
		baseURL: defaultBaseURL,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
	}
	for _, opt := range opts {
		opt(client)
	}
	return client
}

// WithBaseURL переопределяет базовый URL ISS.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		if baseURL != "" {
			c.baseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// WithHTTPClient заменяет HTTP‑клиент по умолчанию.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// ListEngines возвращает список торговых движков.
func (c *Client) ListEngines(ctx context.Context, opts *ListEnginesOptions) (Table, error) {
	var requestOpts RequestOptions
	if opts != nil {
		requestOpts = opts.RequestOptions
	}
	tables, err := c.fetch(ctx, "engines.json", requestOpts, nil)
	if err != nil {
		return Table{}, err
	}
	return tableByName(tables, "engines")
}

// ListMarkets возвращает рынки для указанного движка.
func (c *Client) ListMarkets(ctx context.Context, engine string, opts *ListMarketsOptions) (Table, error) {
	if strings.TrimSpace(engine) == "" {
		return Table{}, fmt.Errorf("требуется параметр engine")
	}
	path := fmt.Sprintf("engines/%s/markets.json", url.PathEscape(engine))
	var requestOpts RequestOptions
	if opts != nil {
		requestOpts = opts.RequestOptions
	}
	tables, err := c.fetch(ctx, path, requestOpts, nil)
	if err != nil {
		return Table{}, err
	}
	return tableByName(tables, "markets")
}

// ListBoards возвращает режимы торгов для движка и рынка.
func (c *Client) ListBoards(ctx context.Context, engine, market string, opts *ListBoardsOptions) (Table, error) {
	if strings.TrimSpace(engine) == "" {
		return Table{}, fmt.Errorf("требуется параметр engine")
	}
	if strings.TrimSpace(market) == "" {
		return Table{}, fmt.Errorf("требуется параметр market")
	}
	path := fmt.Sprintf(
		"engines/%s/markets/%s/boards.json",
		url.PathEscape(engine),
		url.PathEscape(market),
	)
	var requestOpts RequestOptions
	if opts != nil {
		requestOpts = opts.RequestOptions
	}
	tables, err := c.fetch(ctx, path, requestOpts, nil)
	if err != nil {
		return Table{}, err
	}
	return tableByName(tables, "boards")
}

// ListSecurities возвращает инструменты для указанного движка и рынка.
func (c *Client) ListSecurities(
	ctx context.Context,
	engine, market string,
	opts *ListSecuritiesOptions,
) (SecuritiesResponse, error) {
	if strings.TrimSpace(engine) == "" {
		return SecuritiesResponse{}, fmt.Errorf("требуется параметр engine")
	}
	if strings.TrimSpace(market) == "" {
		return SecuritiesResponse{}, fmt.Errorf("требуется параметр market")
	}

	query := url.Values{}
	var requestOpts RequestOptions
	if opts != nil {
		requestOpts = opts.RequestOptions

		// Базовые фильтры
		if opts.Board != "" {
			query.Set("boardid", opts.Board)
		}
		if opts.Query != "" {
			query.Set("q", opts.Query)
		}

		// Расширенные фильтры из документации /engines/.../markets/.../securities
		if opts.MarketPriceBoard != nil && *opts.MarketPriceBoard {
			query.Set("marketprice_board", "1")
		}
		if opts.PrimaryBoard != nil && *opts.PrimaryBoard {
			query.Set("primary_board", "1")
		}
		if opts.Index != nil && *opts.Index {
			query.Set("index", "1")
		}
		if strings.TrimSpace(opts.SecurityCollection) != "" {
			query.Set("security_collection", opts.SecurityCollection)
		}
		if opts.PreviousSession != nil && *opts.PreviousSession {
			query.Set("previous_session", "1")
		}

		// Фильтры-списки
		if len(opts.Securities) > 0 {
			query.Set("securities", strings.Join(opts.Securities, ","))
		}
		if len(opts.Assets) > 0 {
			query.Set("assets", strings.Join(opts.Assets, ","))
		}
		if len(opts.SecTypes) > 0 {
			query.Set("sectypes", strings.Join(opts.SecTypes, ","))
		}

		// Сортировка/ограничения
		if opts.First != nil {
			query.Set("first", fmt.Sprintf("%d", *opts.First))
		}
		if strings.TrimSpace(opts.SortColumn) != "" {
			query.Set("sort_column", opts.SortColumn)
		}
		if strings.TrimSpace(opts.SortOrder) != "" {
			query.Set("sort_order", opts.SortOrder)
		}
		if opts.Leaders != nil && *opts.Leaders {
			query.Set("leaders", "1")
		}
		if opts.Nearest != nil && *opts.Nearest {
			query.Set("nearest", "1")
		}

		// Инкрементальные обновления
		if opts.SeqNum != nil {
			query.Set("seqnum", fmt.Sprintf("%d", *opts.SeqNum))
		}
	}

	path := fmt.Sprintf(
		"engines/%s/markets/%s/securities.json",
		url.PathEscape(engine),
		url.PathEscape(market),
	)
	tables, err := c.fetch(ctx, path, requestOpts, query)
	if err != nil {
		return SecuritiesResponse{}, err
	}

	securities, err := tableByName(tables, "securities")
	if err != nil {
		return SecuritiesResponse{}, err
	}

	response := SecuritiesResponse{Securities: securities}
	if marketData, ok := tables["marketdata"]; ok {
		response.MarketData = &marketData
	}
	if dataversion, ok := tables["dataversion"]; ok {
		response.Dataversion = &dataversion
	}
	if yields, ok := tables["marketdata_yields"]; ok {
		response.MarketDataYields = &yields
	}
	return response, nil
}

// GetSecurityHistory возвращает исторические данные по инструменту.
func (c *Client) GetSecurityHistory(
	ctx context.Context,
	engine, market, security string,
	opts *HistoryOptions,
) (HistoryResponse, error) {
	if strings.TrimSpace(engine) == "" {
		return HistoryResponse{}, fmt.Errorf("требуется параметр engine")
	}
	if strings.TrimSpace(market) == "" {
		return HistoryResponse{}, fmt.Errorf("требуется параметр market")
	}
	if strings.TrimSpace(security) == "" {
		return HistoryResponse{}, fmt.Errorf("требуется параметр security")
	}

	query := url.Values{}
	var requestOpts RequestOptions
	if opts != nil {
		requestOpts = opts.RequestOptions
		if opts.Board != "" {
			query.Set("boardid", opts.Board)
		}
		if opts.From != "" {
			query.Set("from", opts.From)
		}
		if opts.Till != "" {
			query.Set("till", opts.Till)
		}
		if opts.Start != nil {
			query.Set("start", fmt.Sprintf("%d", *opts.Start))
		}
		if opts.Limit != nil {
			query.Set("limit", fmt.Sprintf("%d", *opts.Limit))
		}

		// Расширенные параметры истории из /history/engines/.../markets/.../securities/[security]
		if strings.TrimSpace(opts.SortOrder) != "" {
			query.Set("sort_order", opts.SortOrder)
		}
		if opts.SortOrderDesc != nil && *opts.SortOrderDesc {
			// Устаревший параметр: допускает значение 'DESC' или пусто
			query.Set("sort_order_desc", "DESC")
		}
		if opts.NumTrades != nil {
			query.Set("numtrades", fmt.Sprintf("%d", *opts.NumTrades))
		}
		if strings.TrimSpace(opts.SortColumn) != "" {
			query.Set("sort_column", opts.SortColumn)
		}
		if opts.TradingSession != nil {
			query.Set("tradingsession", fmt.Sprintf("%d", *opts.TradingSession))
		}
		if opts.MarketPriceBoard != nil && *opts.MarketPriceBoard {
			query.Set("marketprice_board", "1")
		}
	}

	path := fmt.Sprintf(
		"history/engines/%s/markets/%s/securities/%s.json",
		url.PathEscape(engine),
		url.PathEscape(market),
		url.PathEscape(security),
	)
	tables, err := c.fetch(ctx, path, requestOpts, query)
	if err != nil {
		return HistoryResponse{}, err
	}

	history, err := tableByName(tables, "history")
	if err != nil {
		return HistoryResponse{}, err
	}

	cursor, err := tableByName(tables, "history.cursor")
	if err != nil {
		return HistoryResponse{}, err
	}

	return HistoryResponse{History: history, Cursor: cursor}, nil
}

func (c *Client) fetch(
	ctx context.Context,
	path string,
	opts RequestOptions,
	query url.Values,
) (map[string]Table, error) {
	baseURL := c.baseURL
	if opts.BaseURL != "" {
		baseURL = strings.TrimRight(opts.BaseURL, "/")
	}

	target, err := url.JoinPath(baseURL, path)
	if err != nil {
		return nil, fmt.Errorf("объединение пути: %w", err)
	}
	if query != nil && len(query) > 0 {
		if opts.Lang != "" {
			query.Set("lang", opts.Lang)
		}
	} else if opts.Lang != "" {
		query = url.Values{"lang": []string{opts.Lang}}
	}
	if query != nil && len(query) > 0 {
		target = fmt.Sprintf("%s?%s", target, query.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("создание запроса: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("выполнение запроса: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("неожиданный статус %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("чтение ответа: %w", err)
	}

	raw := make(map[string]json.RawMessage)
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, fmt.Errorf("декодирование ответа: %w", err)
	}

	tables := make(map[string]Table)
	for name, data := range raw {
		var table rawTable
		if err := json.Unmarshal(data, &table); err != nil {
			continue
		}

		if len(table.Columns) == 0 && table.Data == nil {
			continue
		}

		tables[name] = Table{
			Name:    name,
			Columns: table.Columns,
			Data:    table.Data,
		}
	}

	if len(tables) == 0 {
		return nil, fmt.Errorf("не удалось декодировать таблицы")
	}

	return tables, nil
}

func tableByName(tables map[string]Table, name string) (Table, error) {
	table, ok := tables[name]
	if !ok {
		return Table{}, fmt.Errorf("%w: %s", ErrTableNotFound, name)
	}
	return table, nil
}

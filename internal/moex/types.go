package moex

import "fmt"

// Table — универсальная таблица ответа MOEX ISS.
type Table struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Data    [][]any  `json:"data"`
}

// RecordMap преобразует одну строку в карту по именам колонок.
func (t Table) RecordMap(row []any) (map[string]any, error) {
	if len(row) != len(t.Columns) {
		return nil, fmt.Errorf("row column mismatch: have %d values, want %d", len(row), len(t.Columns))
	}
	result := make(map[string]any, len(t.Columns))
	for i, col := range t.Columns {
		result[col] = row[i]
	}
	return result, nil
}

// Records преобразует все строки в карты по именам колонок.
func (t Table) Records() ([]map[string]any, error) {
	records := make([]map[string]any, 0, len(t.Data))
	for _, row := range t.Data {
		record, err := t.RecordMap(row)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

// HistoryResponse — агрегированный ответ истории из таблиц ISS.
type HistoryResponse struct {
	History Table `json:"history"`
	Cursor  Table `json:"cursor"`
}

// SecuritiesResponse — агрегированный ответ для эндпоинта инструментов (securities).
type SecuritiesResponse struct {
	Securities       Table  `json:"securities"`
	MarketData       *Table `json:"marketdata,omitempty"`
	Dataversion      *Table `json:"dataversion,omitempty"`
	MarketDataYields *Table `json:"marketdata_yields,omitempty"`
}

// RequestOptions — общие опциональные параметры ISS для всех запросов.
type RequestOptions struct {
	Lang    string
	BaseURL string
}

// ListEnginesOptions — параметры запроса ListEngines.
type ListEnginesOptions struct {
	RequestOptions
}

// ListMarketsOptions — параметры запроса ListMarkets.
type ListMarketsOptions struct {
	RequestOptions
}

// ListBoardsOptions — параметры запроса ListBoards.
type ListBoardsOptions struct {
	RequestOptions
}

// ListSecuritiesOptions — параметры запроса ListSecurities.
// Полный набор параметров соответствует документации:
// /iss/engines/[engine]/markets/[market]/securities
type ListSecuritiesOptions struct {
	RequestOptions

	// Базовые фильтры
	Board string // boardid
	Query string // q

	// Расширенные фильтры (таблицы: securities, marketdata, marketdata_yields)
	MarketPriceBoard   *bool  // marketprice_board=1 — отдавать данные только для главного режима
	PrimaryBoard       *bool  // primary_board=1 — только главный режим торговли
	Index              *bool  // index=1 — только бумаги из базы индекса (только для фондового рынка)
	SecurityCollection string // security_collection — фильтр по коллекции
	PreviousSession    *bool  // previous_session=1 — данные предыдущей сессии (forts/options)

	// Фильтры-списки
	Securities []string // securities=GAZP,AFLT,LKOH — список инструментов (до 10)
	Assets     []string // assets=... — коды базового актива (для срочного рынка)
	SecTypes   []string // sectypes=... — типы бумаг (устар. для срочного рынка)

	// Сортировка/подборки
	First      *int   // first — отдать n первых строк (единственный документированный способ ограничить объём)
	SortColumn string // sort_column — поле сортировки
	SortOrder  string // sort_order — asc|desc
	Leaders    *bool  // leaders=1 — лидеры торгов (futures/options, индексы фонд. рынка)
	Nearest    *bool  // nearest=1 — фьючерсы с ближайшей датой погашения

	// Инкрементальные обновления
	SeqNum *int // seqnum — номер обновления (для marketdata)
}

// HistoryOptions — параметры запроса GetSecurityHistory.
// Полный набор параметров соответствует документации:
// /iss/history/engines/[engine]/markets/[market]/securities/[security]
type HistoryOptions struct {
	RequestOptions
	Board string // boardid
	From  string // from (YYYY-MM-DD)
	Till  string // till (YYYY-MM-DD)
	Start *int   // start
	Limit *int   // limit

	// Расширенные параметры истории
	SortOrder        string // sort_order — asc|desc
	SortOrderDesc    *bool  // sort_order_desc (устаревший) — если true, передаём DESC
	NumTrades        *int   // numtrades — минимальное число сделок
	SortColumn       string // sort_column — поле сортировки (TRADEDATE и т.п.)
	TradingSession   *int   // tradingsession — 0 утро, 1 основная, 2 вечерняя, 3 итого (только фондовый)
	MarketPriceBoard *bool  // marketprice_board=1 — только главный режим
}

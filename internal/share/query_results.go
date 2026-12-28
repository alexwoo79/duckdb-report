package share

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	queryResultTTL         = 15 * time.Minute
	maxStoredQueryResults  = 64
	queryResultTableName   = "result"
	queryResultOrderColumn = "__share_row_order"
	queryResultDirectory   = ".query-results"
)

var errQueryResultNotFound = errors.New("查询结果不存在")

type sharedQueryResult struct {
	ID         string
	ShareID    string
	GrantID    string
	QueryID    string
	File       string
	Columns    []model.ShareColumn
	RowCount   int
	Truncated  bool
	Parameters []string
	CreatedAt  time.Time
}

func (m *Manager) queryResultsRoot() string {
	return filepath.Join(m.dataRoot, queryResultDirectory)
}

func (m *Manager) registerQueryResult(result sharedQueryResult) {
	m.queryResultMu.Lock()
	m.queryResults[result.ID] = &result
	m.queryResultMu.Unlock()
}

func (m *Manager) lookupQueryResult(
	identity accessIdentity,
	resultID string,
) (sharedQueryResult, bool) {
	m.queryResultMu.Lock()
	defer m.queryResultMu.Unlock()
	result, ok := m.queryResults[resultID]
	if !ok {
		return sharedQueryResult{}, false
	}
	if result.ShareID != identity.ShareID || result.GrantID != identity.GrantID {
		return sharedQueryResult{}, false
	}
	copied := *result
	copied.Columns = append([]model.ShareColumn{}, result.Columns...)
	copied.Parameters = append([]string{}, result.Parameters...)
	return copied, true
}

func (m *Manager) cleanupQueryResults() {
	m.dataMu.Lock()
	defer m.dataMu.Unlock()

	now := time.Now()
	var removed []sharedQueryResult
	m.queryResultMu.Lock()
	for id, result := range m.queryResults {
		if now.Sub(result.CreatedAt) > queryResultTTL {
			removed = append(removed, *result)
			delete(m.queryResults, id)
		}
	}
	if excess := len(m.queryResults) - maxStoredQueryResults; excess > 0 {
		ordered := make([]*sharedQueryResult, 0, len(m.queryResults))
		for _, result := range m.queryResults {
			ordered = append(ordered, result)
		}
		sort.Slice(ordered, func(left, right int) bool {
			return ordered[left].CreatedAt.Before(ordered[right].CreatedAt)
		})
		for index := 0; index < excess; index++ {
			removed = append(removed, *ordered[index])
			delete(m.queryResults, ordered[index].ID)
		}
	}
	m.queryResultMu.Unlock()

	for _, result := range removed {
		if err := os.Remove(result.File); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("remove expired query result failed", "error", err)
		}
		if err := os.Remove(result.File + ".wal"); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("remove expired query result wal failed", "error", err)
		}
	}
}

func (m *Manager) querySharedResult(
	ctx context.Context,
	identity accessIdentity,
	resultID string,
	request queryRequest,
) (queryResponse, error) {
	m.cleanupQueryResults()

	select {
	case m.querySlots <- struct{}{}:
		defer func() { <-m.querySlots }()
	case <-ctx.Done():
		return queryResponse{}, ctx.Err()
	}

	m.dataMu.RLock()
	defer m.dataMu.RUnlock()

	result, ok := m.lookupQueryResult(identity, resultID)
	if !ok {
		return queryResponse{}, errQueryResultNotFound
	}
	dataset := model.ShareDataset{
		ID:      queryResultTableName,
		Columns: result.Columns,
	}
	return m.queryStoredDataset(
		ctx,
		result.File,
		dataset,
		queryResultOrderColumn,
		request,
	)
}

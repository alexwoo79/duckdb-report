package database

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

// LoadERDiagramInfo loads the optional ER_DIAGRAM manifest from the catalog and
// schema identified by scope. If the manifest or its required columns are
// absent, it returns an unavailable result without error.
func (s *Service) LoadERDiagramInfo(
	ctx context.Context,
	scope model.TableRef,
) (model.ERDiagramInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	manifest := model.TableRef{
		Catalog: scope.Catalog,
		Schema:  scope.Schema,
		Name:    erDiagramTableName,
		Type:    "TABLE",
	}
	available, err := s.tableHasColumnsLocked(
		ctx,
		manifest,
		erDiagramRequiredColumns,
	)
	if err != nil {
		return model.ERDiagramInfo{}, fmt.Errorf(
			"check %s manifest: %w",
			erDiagramTableName,
			err,
		)
	}
	info := model.ERDiagramInfo{
		Available: available,
		Table:     manifest,
		Relations: []model.TableRelation{},
	}
	if !available {
		return info, nil
	}
	relations, err := s.erDiagramRelationsLocked(ctx, manifest)
	if err != nil {
		return model.ERDiagramInfo{}, err
	}
	info.Relations = relations
	return info, nil
}

func (s *Service) erDiagramRelationsLocked(
	ctx context.Context,
	table model.TableRef,
) ([]model.TableRelation, error) {
	manifest := model.TableRef{
		Catalog: table.Catalog,
		Schema:  table.Schema,
		Name:    erDiagramTableName,
	}
	available, err := s.tableHasColumnsLocked(ctx, manifest, erDiagramRequiredColumns)
	if err != nil {
		return nil, fmt.Errorf("check %s manifest: %w", erDiagramTableName, err)
	}
	if !available {
		return nil, nil
	}
	hasRelationLabel, err := s.tableHasColumnsLocked(
		ctx,
		manifest,
		[]string{"relation_label"},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"check %s relation_label column: %w",
			erDiagramTableName,
			err,
		)
	}
	hasCardinality, err := s.tableHasColumnsLocked(
		ctx,
		manifest,
		[]string{"cardinality"},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"check %s cardinality column: %w",
			erDiagramTableName,
			err,
		)
	}
	relationLabelExpression := "''"
	if hasRelationLabel {
		relationLabelExpression = "COALESCE(relation_label, '')"
	}
	cardinalityExpression := "''"
	if hasCardinality {
		cardinalityExpression = "COALESCE(cardinality, '')"
	}

	selectedIsManifest := strings.EqualFold(table.Name, erDiagramTableName)
	query := `
		SELECT
			COALESCE(relation_name, ''),
			` + relationLabelExpression + `,
			` + cardinalityExpression + `,
			COALESCE(source_catalog, ''),
			COALESCE(source_schema, ''),
			COALESCE(source_table, ''),
			COALESCE(source_columns, ''),
			COALESCE(target_catalog, ''),
			COALESCE(target_schema, ''),
			COALESCE(target_table, ''),
			COALESCE(target_columns, '')
		FROM ` + qualifiedManifestTableName(manifest)
	args := make([]any, 0, 6)
	if !selectedIsManifest {
		query += `
		WHERE (source_catalog = ? AND source_schema = ? AND source_table = ?)
		   OR (target_catalog = ? AND target_schema = ? AND target_table = ?)`
		args = append(args,
			table.Catalog,
			table.Schema,
			table.Name,
			table.Catalog,
			table.Schema,
			table.Name,
		)
	}
	query += `
		ORDER BY sort_order, relation_name`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list %s relations: %w", erDiagramTableName, err)
	}
	defer func() { _ = rows.Close() }()

	relations := make([]model.TableRelation, 0)
	rowIndex := 0
	for rows.Next() {
		rowIndex++
		var (
			relationName  string
			relationLabel string
			cardinality   string
			sourceCatalog string
			sourceSchema  string
			sourceTable   string
			sourceColumns string
			targetCatalog string
			targetSchema  string
			targetTable   string
			targetColumns string
		)
		if err := rows.Scan(
			&relationName,
			&relationLabel,
			&cardinality,
			&sourceCatalog,
			&sourceSchema,
			&sourceTable,
			&sourceColumns,
			&targetCatalog,
			&targetSchema,
			&targetTable,
			&targetColumns,
		); err != nil {
			return nil, fmt.Errorf("scan %s relation: %w", erDiagramTableName, err)
		}

		decodedSourceColumns, err := decodeERDiagramColumns(sourceColumns)
		if err != nil {
			return nil, fmt.Errorf(
				"decode %s source_columns for row %d: %w",
				erDiagramTableName,
				rowIndex,
				err,
			)
		}
		decodedTargetColumns, err := decodeERDiagramColumns(targetColumns)
		if err != nil {
			return nil, fmt.Errorf(
				"decode %s target_columns for row %d: %w",
				erDiagramTableName,
				rowIndex,
				err,
			)
		}

		source := relationTableRef(sourceCatalog, sourceSchema, sourceTable)
		target := relationTableRef(targetCatalog, targetSchema, targetTable)
		direction := "outgoing"
		if !selectedIsManifest && sameTable(target, table) && !sameTable(source, table) {
			direction = "incoming"
		}
		if relationName == "" {
			relationName = "逻辑关系"
		}
		relations = append(relations, model.TableRelation{
			Name:          relationName,
			Label:         strings.TrimSpace(relationLabel),
			Cardinality:   normalizeRelationCardinality(cardinality),
			Direction:     direction,
			Source:        source,
			SourceColumns: decodedSourceColumns,
			Target:        target,
			TargetColumns: decodedTargetColumns,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s relations: %w", erDiagramTableName, err)
	}
	return relations, nil
}

func relationLabelFromColumns(columns []string) string {
	cleaned := make([]string, 0, len(columns))
	for _, column := range columns {
		column = strings.TrimSpace(column)
		if column == "" || column == "—" {
			continue
		}
		cleaned = append(cleaned, column)
	}
	return strings.Join(cleaned, " + ")
}

func relationColumnsMatchKey(
	columns []string,
	keys []model.TableKey,
) bool {
	expected := normalizedColumnSet(columns)
	if expected == "" {
		return false
	}
	for _, key := range keys {
		if key.Type != "PRIMARY KEY" && key.Type != "UNIQUE" {
			continue
		}
		if normalizedColumnSet(key.Columns) == expected {
			return true
		}
	}
	return false
}

func normalizedColumnSet(columns []string) string {
	cleaned := make([]string, 0, len(columns))
	for _, column := range columns {
		column = strings.ToLower(strings.TrimSpace(column))
		if column != "" {
			cleaned = append(cleaned, column)
		}
	}
	sort.Strings(cleaned)
	return strings.Join(cleaned, "\x1f")
}

func foreignKeyCardinality(unique, optional bool) string {
	switch {
	case unique && optional:
		return "0..1:0..1"
	case unique:
		return "1:1"
	case optional:
		return "N:0..1"
	default:
		return "N:1"
	}
}

func normalizeRelationCardinality(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	return strings.Join(strings.Fields(value), "")
}

func (s *Service) tableHasColumnsLocked(
	ctx context.Context,
	table model.TableRef,
	columns []string,
) (bool, error) {
	if len(columns) == 0 {
		return true, nil
	}
	placeholders := make([]string, len(columns))
	args := make([]any, 0, len(columns)+3)
	args = append(args, table.Catalog, table.Schema, table.Name)
	for i, column := range columns {
		placeholders[i] = "?"
		args = append(args, strings.ToLower(column))
	}
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT LOWER(column_name))
		FROM information_schema.columns
		WHERE table_catalog = ?
		  AND LOWER(table_schema) = LOWER(?)
		  AND LOWER(table_name) = LOWER(?)
		  AND LOWER(column_name) IN (`+strings.Join(placeholders, ", ")+`)
	`, args...).Scan(&count)
	if err != nil {
		return false, err
	}
	return count == len(columns), nil
}

func decodeERDiagramColumns(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}, nil
	}
	var columns []string
	if err := json.Unmarshal([]byte(raw), &columns); err != nil {
		return nil, err
	}
	if columns == nil {
		columns = []string{}
	}
	return columns, nil
}

func relationTableRef(catalog, schema, name string) model.TableRef {
	relationType := "EXTERNAL"
	if strings.TrimSpace(catalog) != "" || strings.TrimSpace(schema) != "" {
		relationType = "TABLE"
	}
	return model.TableRef{
		Catalog: catalog,
		Schema:  schema,
		Name:    name,
		Type:    relationType,
	}
}

func qualifiedManifestTableName(table model.TableRef) string {
	parts := make([]string, 0, 3)
	if strings.TrimSpace(table.Catalog) != "" {
		parts = append(parts, quoteIdentifier(table.Catalog))
	}
	if strings.TrimSpace(table.Schema) != "" {
		parts = append(parts, quoteIdentifier(table.Schema))
	}
	parts = append(parts, quoteIdentifier(table.Name))
	return strings.Join(parts, ".")
}

func sameTable(left, right model.TableRef) bool {
	return left.Catalog == right.Catalog &&
		left.Schema == right.Schema &&
		left.Name == right.Name
}

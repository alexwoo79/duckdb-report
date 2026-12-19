package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/erdiagram"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/spf13/cobra"
)

type erDiagramExportResult struct {
	Output    string `json:"output"`
	Format    string `json:"format"`
	View      string `json:"view"`
	Theme     string `json:"theme"`
	Tables    int    `json:"tables"`
	Relations int    `json:"relations"`
	Bytes     int    `json:"bytes"`
}

func newERDiagramCommand(exampleFS fs.FS, options *rootOptions) *cobra.Command {
	var format string
	var output string
	var view string
	var tableQuery string
	var themeName string
	var fontPath string
	var scale float64
	var compact bool
	command := &cobra.Command{
		Use:   "er-diagram",
		Short: "Export an ER diagram from workspace metadata",
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return &usageError{err: err}
			}
			format = strings.ToLower(strings.TrimSpace(format))
			if format != "svg" && format != "png" {
				return usagef("--format must be svg or png")
			}
			view = strings.ToLower(strings.TrimSpace(view))
			if view != "fields" && view != "workflow" {
				return usagef("--view must be fields or workflow")
			}
			if scale <= 0 || scale > 4 {
				return usagef("--scale must be greater than 0 and at most 4")
			}
			if _, err := erdiagram.ThemeByName(themeName); err != nil {
				return usagef("%s", err)
			}
			if err := validateERDiagramOutputFlag(output, format); err != nil {
				return err
			}
			return nil
		},
		RunE: func(command *cobra.Command, _ []string) error {
			ctx, cancel := context.WithTimeout(
				command.Context(),
				2*time.Minute,
			)
			defer cancel()
			return useRuntime(ctx, exampleFS, options, func(runtime *cliRuntime) error {
				graph, err := buildWorkspaceERDiagram(
					ctx,
					runtime,
					tableQuery,
					view,
					compact,
				)
				if err != nil {
					return err
				}
				theme, err := erdiagram.ThemeByName(themeName)
				if err != nil {
					return err
				}
				layout := erdiagram.Build(graph, theme)
				var data []byte
				switch format {
				case "svg":
					data = erdiagram.SVG(layout)
				case "png":
					data, err = erdiagram.PNG(layout, scale, fontPath)
					if err != nil {
						return err
					}
				}
				destination, err := resolveERDiagramOutput(
					runtime,
					output,
					format,
					view,
				)
				if err != nil {
					return err
				}
				if err := os.MkdirAll(
					filepath.Dir(destination),
					0o755,
				); err != nil {
					return fmt.Errorf("create er diagram directory: %w", err)
				}
				if err := os.WriteFile(destination, data, 0o644); err != nil {
					return fmt.Errorf("write er diagram output: %w", err)
				}
				result := erDiagramExportResult{
					Output:    runtime.store.Relative(destination),
					Format:    format,
					View:      view,
					Theme:     theme.Name,
					Tables:    len(graph.Nodes),
					Relations: len(graph.Relations),
					Bytes:     len(data),
				}
				return writeResult(
					command.OutOrStdout(),
					options.json,
					result,
					func() error {
						_, err := fmt.Fprintf(
							command.OutOrStdout(),
							"exported %s (%d tables, %d relations, %d bytes)\n",
							result.Output,
							result.Tables,
							result.Relations,
							result.Bytes,
						)
						return err
					},
				)
			})
		},
	}
	command.Flags().StringVar(
		&format,
		"format",
		"svg",
		"output format: svg or png",
	)
	command.Flags().StringVar(
		&output,
		"output",
		"",
		"output file path (workspace-relative or absolute; default exports/er-diagram.<format> or exports/er-diagram-workflow.<format>)",
	)
	command.Flags().StringVar(
		&view,
		"view",
		"fields",
		"diagram view: fields or workflow",
	)
	command.Flags().StringVar(
		&tableQuery,
		"table",
		"",
		"focus the diagram on a table name or schema-qualified table name",
	)
	command.Flags().StringVar(
		&themeName,
		"theme",
		"dark",
		"diagram theme: dark or light",
	)
	command.Flags().StringVar(
		&fontPath,
		"font",
		"",
		"font file for PNG text rendering (TTF/TTC); defaults to a system CJK font",
	)
	command.Flags().Float64Var(
		&scale,
		"scale",
		2,
		"PNG pixel density multiplier (1-4; ignored for SVG)",
	)
	command.Flags().BoolVar(
		&compact,
		"compact",
		false,
		"show only related columns plus up to 8 columns per table",
	)
	return command
}

func validateERDiagramOutputFlag(output, format string) error {
	if strings.TrimSpace(output) == "" {
		return nil
	}
	extension := strings.ToLower(filepath.Ext(output))
	if extension == "" {
		return nil
	}
	if extension != "."+format {
		return usagef(
			"--output extension %q must match --format %q",
			extension,
			format,
		)
	}
	return nil
}

func resolveERDiagramOutput(
	runtime *cliRuntime,
	output string,
	format string,
	view string,
) (string, error) {
	value := strings.TrimSpace(output)
	if value == "" {
		name := "er-diagram." + format
		if view == "workflow" {
			name = "er-diagram-workflow." + format
		}
		value = filepath.Join("exports", name)
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value), nil
	}
	resolved := filepath.Clean(filepath.Join(runtime.store.Root, value))
	relative, err := filepath.Rel(runtime.store.Root, resolved)
	if err != nil {
		return "", fmt.Errorf("resolve er diagram output: %w", err)
	}
	if relative == "." ||
		relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", usagef("--output escapes the workspace: %s", output)
	}
	if filepath.Ext(resolved) == "" {
		resolved += "." + format
	}
	return resolved, nil
}

func buildWorkspaceERDiagram(
	ctx context.Context,
	runtime *cliRuntime,
	tableQuery string,
	view string,
	compact bool,
) (erdiagram.Graph, error) {
	tables, err := runtime.database.ListTables(ctx)
	if err != nil {
		return erdiagram.Graph{}, err
	}
	tableByKey := make(map[string]model.TableRef, len(tables))
	var manifest *model.TableRef
	for _, table := range tables {
		tableByKey[erdiagram.TableKey(table)] = table
		if strings.EqualFold(table.Name, "ER_DIAGRAM") {
			copyValue := table
			manifest = &copyValue
		}
	}

	infoCache := make(map[string]model.TableEditorInfo)
	loadInfo := func(table model.TableRef) (model.TableEditorInfo, error) {
		key := erdiagram.TableKey(table)
		if cached, ok := infoCache[key]; ok {
			return cached, nil
		}
		info, err := runtime.database.LoadTableEditorInfo(ctx, table)
		if err != nil {
			return model.TableEditorInfo{}, fmt.Errorf(
				"load table metadata for %s: %w",
				table.Name,
				err,
			)
		}
		infoCache[key] = info
		return info, nil
	}

	relations := make([]model.TableRelation, 0)
	seenRelations := make(map[string]struct{})
	addRelation := func(relation model.TableRelation) {
		key := erDiagramRelationKey(relation)
		if _, exists := seenRelations[key]; exists {
			return
		}
		seenRelations[key] = struct{}{}
		relations = append(relations, relation)
	}

	if view == "workflow" {
		if manifest == nil {
			return erdiagram.Graph{}, errors.New(
				"no ER_DIAGRAM table found; create ER_DIAGRAM or use --view fields",
			)
		}
		info, err := runtime.database.LoadERDiagramInfo(ctx, *manifest)
		if err != nil {
			return erdiagram.Graph{}, fmt.Errorf(
				"load ER_DIAGRAM workflow: %w",
				err,
			)
		}
		if !info.Available {
			return erdiagram.Graph{}, errors.New(
				"ER_DIAGRAM table is missing required columns",
			)
		}
		for _, relation := range info.Relations {
			relation.SourceColumns = []string{}
			relation.TargetColumns = []string{}
			addRelation(relation)
		}
	}
	if view == "fields" {
		for _, table := range tables {
			if manifest != nil && sameDiagramTable(table, *manifest) {
				continue
			}
			info, err := loadInfo(table)
			if err != nil {
				return erdiagram.Graph{}, err
			}
			for _, relation := range info.Relations {
				addRelation(relation)
			}
		}
	}
	if len(relations) == 0 {
		if view == "workflow" {
			return erdiagram.Graph{}, errors.New(
				"no workflow relationships found in ER_DIAGRAM",
			)
		}
		return erdiagram.Graph{}, errors.New(
			"no field relationships found in workspace; define physical foreign keys or use --view workflow",
		)
	}

	var selected *model.TableRef
	if strings.TrimSpace(tableQuery) != "" {
		found, err := findERDiagramTable(tableQuery, tables, relations)
		if err != nil {
			return erdiagram.Graph{}, err
		}
		if manifest != nil && strings.EqualFold(found.Name, "ER_DIAGRAM") {
			selected = nil
		} else {
			selected = &found
			filtered := make([]model.TableRelation, 0, len(relations))
			for _, relation := range relations {
				if sameDiagramTable(relation.Source, found) ||
					sameDiagramTable(relation.Target, found) {
					filtered = append(filtered, relation)
				}
			}
			if len(filtered) == 0 {
				return erdiagram.Graph{}, fmt.Errorf(
					"table %q has no relationships to export",
					found.Name,
				)
			}
			relations = filtered
		}
	}

	references := make([]model.TableRef, 0)
	referenceSeen := make(map[string]struct{})
	addReference := func(table model.TableRef) model.TableRef {
		ref := normalizeDiagramRef(table)
		key := erdiagram.TableKey(ref)
		if physical, exists := tableByKey[key]; exists {
			ref = normalizeDiagramRef(physical)
		}
		if _, exists := referenceSeen[key]; !exists {
			referenceSeen[key] = struct{}{}
			references = append(references, ref)
		}
		return ref
	}
	for _, relation := range relations {
		addReference(relation.Source)
		addReference(relation.Target)
	}
	if selected != nil {
		addReference(*selected)
	}

	nodes := make([]erdiagram.NodeInput, 0, len(references))
	for _, reference := range references {
		key := erdiagram.TableKey(reference)
		physical, exists := tableByKey[key]
		if exists {
			info, err := loadInfo(physical)
			if err != nil {
				return erdiagram.Graph{}, err
			}
			columns := info.Columns
			keyColumns := make([]string, 0)
			if view == "workflow" {
				columns = nil
				keyColumns = nil
			} else {
				seenKeys := make(map[string]struct{})
				for _, key := range info.Keys {
					for _, column := range key.Columns {
						lower := strings.ToLower(column)
						if _, seen := seenKeys[lower]; !seen {
							seenKeys[lower] = struct{}{}
							keyColumns = append(keyColumns, column)
						}
					}
				}
				for _, column := range info.KeyColumns {
					lower := strings.ToLower(column)
					if _, seen := seenKeys[lower]; !seen {
						seenKeys[lower] = struct{}{}
						keyColumns = append(keyColumns, column)
					}
				}
			}
			nodes = append(nodes, erdiagram.NodeInput{
				Table:      normalizeDiagramRef(physical),
				Columns:    columns,
				KeyColumns: keyColumns,
				External:   false,
			})
			continue
		}
		columns := make([]model.ColumnRef, 0)
		columnNames := make([]string, 0)
		if view != "workflow" {
			for _, relation := range relations {
				if sameDiagramTable(relation.Source, reference) {
					columnNames = appendDiagramColumns(
						columnNames,
						relation.SourceColumns,
					)
				}
				if sameDiagramTable(relation.Target, reference) {
					columnNames = appendDiagramColumns(
						columnNames,
						relation.TargetColumns,
					)
				}
			}
		}
		for _, name := range columnNames {
			columns = append(columns, model.ColumnRef{Name: name})
		}
		nodes = append(nodes, erdiagram.NodeInput{
			Table:    reference,
			Columns:  columns,
			External: true,
		})
	}

	title := "ER Diagram"
	if view == "workflow" {
		title = "Data Workflow"
	}
	if selected != nil {
		suffix := "ER Diagram"
		if view == "workflow" {
			suffix = "Data Workflow"
		}
		title = selected.Name + " " + suffix
	}
	return erdiagram.Graph{
		Title:         title,
		Nodes:         nodes,
		Relations:     relations,
		SelectedTable: selected,
		Compact:       compact,
		HideGroups:    view == "fields",
	}, nil
}

func normalizeDiagramRef(table model.TableRef) model.TableRef {
	table.Catalog = strings.TrimSpace(table.Catalog)
	table.Schema = strings.TrimSpace(table.Schema)
	table.Name = strings.TrimSpace(table.Name)
	table.Type = strings.TrimSpace(table.Type)
	return table
}

func sameDiagramTable(left, right model.TableRef) bool {
	return erdiagram.TableKey(normalizeDiagramRef(left)) ==
		erdiagram.TableKey(normalizeDiagramRef(right))
}

func erDiagramRelationKey(relation model.TableRelation) string {
	return strings.Join([]string{
		erdiagram.TableKey(normalizeDiagramRef(relation.Source)),
		erdiagram.TableKey(normalizeDiagramRef(relation.Target)),
		relation.Name,
		strings.Join(relation.SourceColumns, "\x1f"),
		strings.Join(relation.TargetColumns, "\x1f"),
	}, "\x1e")
}

func appendDiagramColumns(destination []string, values []string) []string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || value == "—" {
			continue
		}
		exists := false
		for _, existing := range destination {
			if strings.EqualFold(existing, value) {
				exists = true
				break
			}
		}
		if !exists {
			destination = append(destination, value)
		}
	}
	return destination
}

func findERDiagramTable(
	query string,
	tables []model.TableRef,
	relations []model.TableRelation,
) (model.TableRef, error) {
	normalized := strings.ToLower(strings.TrimSpace(query))
	if normalized == "" {
		return model.TableRef{}, errors.New("table name is empty")
	}
	matches := make([]model.TableRef, 0)
	addMatch := func(table model.TableRef) {
		ref := normalizeDiagramRef(table)
		for _, existing := range matches {
			if sameDiagramTable(existing, ref) {
				return
			}
		}
		matches = append(matches, ref)
	}
	for _, table := range tables {
		if diagramTableMatches(normalized, table) {
			addMatch(table)
		}
	}
	if len(matches) == 0 {
		for _, relation := range relations {
			if diagramTableMatches(normalized, relation.Source) {
				addMatch(relation.Source)
			}
			if diagramTableMatches(normalized, relation.Target) {
				addMatch(relation.Target)
			}
		}
	}
	switch len(matches) {
	case 0:
		return model.TableRef{}, fmt.Errorf("table %q not found in workspace", query)
	case 1:
		return matches[0], nil
	default:
		return model.TableRef{}, fmt.Errorf(
			"table %q is ambiguous; use schema-qualified name",
			query,
		)
	}
}

func diagramTableMatches(query string, table model.TableRef) bool {
	table = normalizeDiagramRef(table)
	candidates := []string{
		table.Name,
		table.Schema + "." + table.Name,
		table.Catalog + "." + table.Schema + "." + table.Name,
	}
	for _, candidate := range candidates {
		if strings.ToLower(candidate) == query {
			return true
		}
	}
	return false
}

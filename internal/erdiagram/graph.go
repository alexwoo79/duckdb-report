package erdiagram

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const (
	// NodeWidth is the layout width of each table node.
	NodeWidth = 284
	// HeaderHeight is the height of a node's title band.
	HeaderHeight = 46
	// ColumnsPadding is the vertical padding around a node's column list.
	ColumnsPadding = 5
	// ColumnHeight is the height of one rendered column row.
	ColumnHeight = 28
	// FooterHeight is the height of the hidden-columns footer.
	FooterHeight = 28
	// EmptyNodeHeight is the body height used when a node has no columns.
	EmptyNodeHeight = 30
	// CompactColumns is the number of columns preserved in compact mode.
	CompactColumns = 8
	// ColumnGap is the horizontal gap between standard node columns.
	ColumnGap = 92
	// SelfLoopColumnGap widens a column to make room for self-relation loops.
	SelfLoopColumnGap = 210
	// SelfLoopBulge is the horizontal distance a self-loop extends past a node.
	SelfLoopBulge = 44
	// SelfLoopLabelSpace is the right-side space reserved for self-loop labels.
	SelfLoopLabelSpace = 170
	// NodeGap is the vertical gap between sibling nodes.
	NodeGap = 26
	// GroupGap is the vertical gap between semantic table groups.
	GroupGap = 84
	// CanvasPaddingX is the horizontal padding around the diagram bounds.
	CanvasPaddingX = 52
	// CanvasPaddingY is the vertical padding around the diagram bounds.
	CanvasPaddingY = 62
	// GroupHeaderSpace is the space reserved above nodes for a group label.
	GroupHeaderSpace = 42
)

// NodeInput describes one table and its columns before layout.
type NodeInput struct {
	Table      model.TableRef
	Columns    []model.ColumnRef
	KeyColumns []string
	External   bool
}

// Graph is the input to [Build]. Nodes are deduplicated by table identity, and
// Relations are drawn only when both endpoints are present. Compact keeps key
// and relation-relevant columns visible, while HideGroups suppresses grouping.
type Graph struct {
	Title         string
	Nodes         []NodeInput
	Relations     []model.TableRelation
	SelectedTable *model.TableRef
	Compact       bool
	HideGroups    bool
}

// Theme defines the color palette used by SVG and PNG diagram renderers.
type Theme struct {
	Name         string
	Background   color.RGBA
	Panel        color.RGBA
	Panel2       color.RGBA
	Panel3       color.RGBA
	Border       color.RGBA
	BorderStrong color.RGBA
	Text         color.RGBA
	Muted        color.RGBA
	Subtle       color.RGBA
	Blue         color.RGBA
	Teal         color.RGBA
	Orange       color.RGBA
	Red          color.RGBA
	Violet       color.RGBA
	Grid         color.RGBA
}

// Point is a two-dimensional coordinate in diagram layout space.
type Point struct {
	X float64
	Y float64
}

// Column is a table column projected into a rendered node.
type Column struct {
	Name       string
	Type       string
	IsKey      bool
	IsRelevant bool
}

// Node is a positioned table box in a computed diagram layout.
type Node struct {
	Table      model.TableRef
	External   bool
	Rank       int
	GroupKey   string
	GroupLabel string
	Columns    []Column
	Visible    []Column
	Hidden     int
	HasFooter  bool
	X          float64
	Y          float64
	Width      float64
	Height     float64
}

// Group is the bounding box surrounding a set of related table nodes.
type Group struct {
	Key         string
	Label       string
	Accent      color.RGBA
	Left        float64
	Top         float64
	Width       float64
	Height      float64
	NodeIndexes []int
}

// Edge is a routed relation between two laid-out nodes, including its path and
// optional label position.
type Edge struct {
	Relation      model.TableRelation
	SourceIndex   int
	TargetIndex   int
	Points        []Point
	RoundedPoints []Point
	Path          string
	LabelX        float64
	LabelY        float64
	ColorKey      string
}

// Layout contains the complete geometry and theme needed to render a diagram.
type Layout struct {
	Title         string
	Theme         Theme
	Nodes         []Node
	Groups        []Group
	Edges         []Edge
	SelectedTable *model.TableRef
	MinX          float64
	MinY          float64
	Width         float64
	Height        float64
}

type edgeSpec struct {
	relation    model.TableRelation
	sourceIndex int
	targetIndex int
	colorKey    string
}

var (
	darkTheme = Theme{
		Name:         "dark",
		Background:   rgba(15, 23, 36, 255),
		Panel:        rgba(26, 36, 51, 255),
		Panel2:       rgba(32, 45, 64, 255),
		Panel3:       rgba(41, 58, 82, 255),
		Border:       rgba(148, 163, 184, 46),
		BorderStrong: rgba(148, 163, 184, 87),
		Text:         rgba(231, 238, 248, 255),
		Muted:        rgba(169, 182, 202, 255),
		Subtle:       rgba(139, 155, 177, 255),
		Blue:         rgba(96, 165, 250, 255),
		Teal:         rgba(45, 212, 191, 255),
		Orange:       rgba(251, 146, 60, 255),
		Red:          rgba(251, 113, 133, 255),
		Violet:       rgba(167, 139, 250, 255),
		Grid:         rgba(148, 163, 184, 31),
	}
	lightTheme = Theme{
		Name:         "light",
		Background:   rgba(247, 249, 252, 255),
		Panel:        rgba(255, 255, 255, 255),
		Panel2:       rgba(245, 248, 253, 255),
		Panel3:       rgba(234, 242, 253, 255),
		Border:       rgba(30, 64, 120, 31),
		BorderStrong: rgba(30, 64, 120, 61),
		Text:         rgba(30, 41, 59, 255),
		Muted:        rgba(85, 97, 115, 255),
		Subtle:       rgba(116, 128, 149, 255),
		Blue:         rgba(37, 99, 235, 255),
		Teal:         rgba(15, 118, 110, 255),
		Orange:       rgba(180, 83, 9, 255),
		Red:          rgba(185, 28, 28, 255),
		Violet:       rgba(124, 58, 237, 255),
		Grid:         rgba(37, 99, 235, 23),
	}
)

func rgba(red, green, blue, alpha uint8) color.RGBA {
	return color.RGBA{R: red, G: green, B: blue, A: alpha}
}

// ThemeByName returns the built-in dark or light diagram theme. An empty name
// selects the dark theme, and an unknown name returns an error.
func ThemeByName(name string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "dark":
		return darkTheme, nil
	case "light":
		return lightTheme, nil
	default:
		return Theme{}, fmt.Errorf("unknown er diagram theme %q", name)
	}
}

// TableKey returns a stable identity key for a table reference using its
// catalog, schema, and name. It is intended for map lookups rather than display.
func TableKey(table model.TableRef) string {
	return table.Catalog + "\x00" + table.Schema + "\x00" + table.Name
}

func relationDisplayLabel(relation model.TableRelation) string {
	label := strings.TrimSpace(relation.Label)
	if label == "" {
		label = strings.TrimSpace(relation.Name)
	}
	cardinality := strings.TrimSpace(relation.Cardinality)
	if cardinality != "" {
		return label + " · " + cardinality
	}
	return label
}

func sameTable(left, right model.TableRef) bool {
	return TableKey(left) == TableKey(right)
}

func normalizeRef(table model.TableRef) model.TableRef {
	table.Catalog = strings.TrimSpace(table.Catalog)
	table.Schema = strings.TrimSpace(table.Schema)
	table.Name = strings.TrimSpace(table.Name)
	table.Type = strings.TrimSpace(table.Type)
	return table
}

func edgeColorKey(name string) string {
	lower := strings.ToLower(name)
	switch {
	case containsAny(name, "过滤", "视图") ||
		containsEnglishToken(lower, "filter", "view"):
		return "view"
	case containsAny(name, "映射", "连接") ||
		containsEnglishToken(lower, "join", "map"):
		return "map"
	case containsAny(name, "回填", "更新", "写入") ||
		containsEnglishToken(lower, "upsert", "update", "write", "fill"):
		return "fill"
	case containsAny(name, "汇总", "聚合", "分组") ||
		containsEnglishToken(lower, "summary", "summarize", "aggregate", "agg"):
		return "agg"
	case containsAny(name, "加载", "抽取") ||
		containsEnglishToken(lower, "load", "extract"):
		return "load"
	default:
		return "fk"
	}
}

func containsEnglishToken(value string, tokens ...string) bool {
	for _, token := range tokens {
		offset := 0
		for offset < len(value) {
			index := strings.Index(value[offset:], token)
			if index < 0 {
				break
			}
			position := offset + index
			beforeLetter := position > 0 &&
				value[position-1] >= 'a' &&
				value[position-1] <= 'z'
			afterIndex := position + len(token)
			afterLetter := afterIndex < len(value) &&
				value[afterIndex] >= 'a' &&
				value[afterIndex] <= 'z'
			if !beforeLetter && !afterLetter {
				return true
			}
			offset = afterIndex
		}
	}
	return false
}

func foreignKeyColorKey(target string) string {
	var hash uint32
	for _, character := range strings.ToLower(strings.TrimSpace(target)) {
		hash = hash*33 + uint32(character)
	}
	return fmt.Sprintf("fk-%d", hash%5)
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func groupLabelFor(name, tableType string, external bool, rank int) string {
	lower := strings.ToLower(name)
	switch {
	case external:
		return "数据源"
	case strings.Contains(strings.ToUpper(tableType), "VIEW") ||
		strings.HasPrefix(lower, "view_") ||
		strings.Contains(name, "视图"):
		return "视图层"
	case containsAny(lower, "映射", "map"):
		return "映射层"
	case containsAny(lower, "汇总", "summary", "agg"):
		return "汇总层"
	case containsAny(name, "合同台账", "成果") || containsAny(lower, "result"):
		return "成果层"
	case containsAny(name, "明细") || containsAny(lower, "detail", "ledger"):
		return "采集层"
	case rank == 0:
		return "基础表"
	default:
		return "数据表"
	}
}

func nodeKindLabel(tableType string, external bool) string {
	switch {
	case external:
		return "SOURCE"
	case strings.Contains(strings.ToUpper(tableType), "VIEW"):
		return "VIEW"
	case strings.Contains(strings.ToUpper(tableType), "TABLE"):
		return "TABLE"
	case strings.TrimSpace(tableType) != "":
		return strings.TrimSpace(tableType)
	default:
		return "TABLE"
	}
}

// Build computes a deterministic diagram layout from graph. It deduplicates
// nodes, assigns semantic groups and columns, routes relation edges, and
// calculates canvas bounds. An empty theme uses the built-in dark theme.
func Build(graph Graph, theme Theme) Layout {
	title := strings.TrimSpace(graph.Title)
	if title == "" {
		title = "ER Diagram"
	}
	if theme.Name == "" {
		theme = darkTheme
	}

	nodeIndex := make(map[string]int, len(graph.Nodes))
	nodes := make([]Node, 0, len(graph.Nodes))
	for _, input := range graph.Nodes {
		ref := normalizeRef(input.Table)
		key := TableKey(ref)
		if _, exists := nodeIndex[key]; exists {
			continue
		}
		nodeIndex[key] = len(nodes)
		columns := make([]Column, 0, len(input.Columns))
		keyColumns := make(map[string]struct{}, len(input.KeyColumns))
		for _, column := range input.KeyColumns {
			keyColumns[strings.ToLower(strings.TrimSpace(column))] = struct{}{}
		}
		for _, column := range input.Columns {
			columns = append(columns, Column{
				Name:  column.Name,
				Type:  column.Type,
				IsKey: hasKey(keyColumns, column.Name),
			})
		}
		external := input.External || len(columns) == 0
		if strings.TrimSpace(ref.Type) == "" {
			if strings.HasPrefix(strings.ToLower(ref.Name), "view_") {
				ref.Type = "VIEW"
			} else if external {
				ref.Type = "EXTERNAL"
			} else {
				ref.Type = "TABLE"
			}
		}
		nodes = append(nodes, Node{
			Table:    ref,
			External: external,
			Columns:  columns,
		})
	}

	relevant := make([][]string, len(nodes))
	edgeSpecs := make([]edgeSpec, 0, len(graph.Relations))
	for _, relation := range graph.Relations {
		sourceKey := TableKey(normalizeRef(relation.Source))
		targetKey := TableKey(normalizeRef(relation.Target))
		sourceIndex, sourceOK := nodeIndex[sourceKey]
		targetIndex, targetOK := nodeIndex[targetKey]
		if !sourceOK || !targetOK {
			continue
		}
		relevant[sourceIndex] = appendUniqueColumns(
			relevant[sourceIndex],
			relation.SourceColumns,
		)
		relevant[targetIndex] = appendUniqueColumns(
			relevant[targetIndex],
			relation.TargetColumns,
		)
		colorKey := edgeColorKey(relation.Name)
		if colorKey == "fk" {
			colorKey = foreignKeyColorKey(relation.Target.Name)
		}
		edgeSpecs = append(edgeSpecs, edgeSpec{
			relation:    relation,
			sourceIndex: sourceIndex,
			targetIndex: targetIndex,
			colorKey:    colorKey,
		})
	}

	for index := range nodes {
		node := &nodes[index]
		if len(node.Columns) == 0 {
			for _, columnName := range relevant[index] {
				node.Columns = append(node.Columns, Column{
					Name:       columnName,
					IsRelevant: true,
				})
			}
		}
		matchedRelevant := make([]string, 0, len(relevant[index]))
		for _, requested := range relevant[index] {
			for _, column := range node.Columns {
				if strings.EqualFold(column.Name, requested) {
					matchedRelevant = appendUniqueColumns(
						matchedRelevant,
						[]string{column.Name},
					)
					break
				}
			}
		}
		relevantSet := make(map[string]struct{}, len(matchedRelevant))
		for _, name := range matchedRelevant {
			relevantSet[strings.ToLower(name)] = struct{}{}
		}
		for columnIndex := range node.Columns {
			_, node.Columns[columnIndex].IsRelevant = relevantSet[strings.ToLower(node.Columns[columnIndex].Name)]
		}
		node.Visible = node.Columns
		node.Hidden = 0
		node.HasFooter = false
		if graph.Compact && len(node.Columns) > CompactColumns {
			visible := make([]Column, 0, CompactColumns)
			seen := make(map[string]struct{}, CompactColumns)
			for _, name := range matchedRelevant {
				for _, column := range node.Columns {
					if !strings.EqualFold(column.Name, name) {
						continue
					}
					key := strings.ToLower(column.Name)
					if _, ok := seen[key]; !ok {
						seen[key] = struct{}{}
						visible = append(visible, column)
					}
					break
				}
				if len(visible) >= CompactColumns {
					break
				}
			}
			for _, column := range node.Columns {
				if len(visible) >= CompactColumns {
					break
				}
				key := strings.ToLower(column.Name)
				if _, ok := seen[key]; !ok {
					seen[key] = struct{}{}
					visible = append(visible, column)
				}
			}
			node.Visible = visible
			node.Hidden = len(node.Columns) - len(visible)
			node.HasFooter = node.Hidden > 0
		}
		if len(node.Visible) == 0 {
			node.Height = HeaderHeight + EmptyNodeHeight
		} else {
			node.Height = HeaderHeight + ColumnsPadding*2 +
				float64(len(node.Visible))*ColumnHeight
			if node.HasFooter {
				node.Height += FooterHeight
			}
		}
		node.Width = NodeWidth
	}

	ranks := computeRanks(nodes, edgeSpecs)
	for index := range nodes {
		nodes[index].Rank = ranks[index]
		nodes[index].GroupLabel = groupLabelFor(
			nodes[index].Table.Name,
			nodes[index].Table.Type,
			nodes[index].External,
			nodes[index].Rank,
		)
		nodes[index].GroupKey = fmt.Sprintf(
			"%d::%s",
			nodes[index].Rank,
			nodes[index].GroupLabel,
		)
	}

	hasSelfEdge := false
	for _, spec := range edgeSpecs {
		if spec.sourceIndex == spec.targetIndex {
			hasSelfEdge = true
			break
		}
	}
	groups := make([]Group, 0)
	if graph.HideGroups {
		arrangeNodesWithoutGroups(&nodes, hasSelfEdge)
	} else {
		groups = arrangeNodes(&nodes, hasSelfEdge)
	}
	for index := range groups {
		accents := []color.RGBA{theme.Blue, theme.Teal, theme.Orange, theme.Red}
		groups[index].Accent = accents[index%len(accents)]
	}

	edges := make([]Edge, 0, len(edgeSpecs))
	for _, spec := range edgeSpecs {
		source := &nodes[spec.sourceIndex]
		target := &nodes[spec.targetIndex]
		points := edgePoints(
			source,
			target,
			spec.relation.SourceColumns,
			spec.relation.TargetColumns,
		)
		labelX, labelY := edgeLabelPoint(points)
		edges = append(edges, Edge{
			Relation:      spec.relation,
			SourceIndex:   spec.sourceIndex,
			TargetIndex:   spec.targetIndex,
			Points:        points,
			RoundedPoints: roundedPoints(points, 10),
			Path:          roundedPath(points, 10),
			LabelX:        labelX,
			LabelY:        labelY,
			ColorKey:      spec.colorKey,
		})
	}
	placeEdgeLabels(edges, nodes)

	minX, minY, maxX, maxY := layoutBounds(groups, nodes, edges, hasSelfEdge)
	return Layout{
		Title:         title,
		Theme:         theme,
		Nodes:         nodes,
		Groups:        groups,
		Edges:         edges,
		SelectedTable: graph.SelectedTable,
		MinX:          minX,
		MinY:          minY,
		Width:         maxX - minX,
		Height:        maxY - minY,
	}
}

func hasKey(keys map[string]struct{}, name string) bool {
	_, ok := keys[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func appendUniqueColumns(destination []string, values []string) []string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || value == "—" {
			continue
		}
		found := false
		for _, existing := range destination {
			if strings.EqualFold(existing, value) {
				found = true
				break
			}
		}
		if !found {
			destination = append(destination, value)
		}
	}
	return destination
}

func computeRanks(nodes []Node, edges []edgeSpec) []int {
	count := len(nodes)
	if count == 0 {
		return nil
	}
	adjacency := make([][]int, count)
	indegree := make([]int, count)
	for _, edge := range edges {
		if edge.sourceIndex == edge.targetIndex {
			continue
		}
		adjacency[edge.sourceIndex] = append(
			adjacency[edge.sourceIndex],
			edge.targetIndex,
		)
		indegree[edge.targetIndex]++
	}
	ranks := make([]int, count)
	queue := make([]int, 0, count)
	for index := range nodes {
		if indegree[index] == 0 {
			queue = append(queue, index)
		}
	}
	sort.Slice(queue, func(left, right int) bool {
		return nodeSortKey(nodes[queue[left]]) < nodeSortKey(nodes[queue[right]])
	})
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, next := range adjacency[current] {
			if ranks[next] < ranks[current]+1 {
				ranks[next] = ranks[current] + 1
			}
			indegree[next]--
			if indegree[next] == 0 {
				queue = append(queue, next)
				sort.Slice(queue, func(left, right int) bool {
					return nodeSortKey(nodes[queue[left]]) < nodeSortKey(nodes[queue[right]])
				})
			}
		}
	}
	maxRank := 0
	for _, rank := range ranks {
		if rank > maxRank {
			maxRank = rank
		}
	}
	for index := range nodes {
		if indegree[index] > 0 {
			ranks[index] = maxRank + 1
		}
	}
	unique := make([]int, 0, count)
	seen := make(map[int]struct{}, count)
	for _, rank := range ranks {
		if _, exists := seen[rank]; !exists {
			seen[rank] = struct{}{}
			unique = append(unique, rank)
		}
	}
	sort.Ints(unique)
	compressed := make(map[int]int, len(unique))
	for index, rank := range unique {
		compressed[rank] = index
	}
	result := make([]int, count)
	for index, rank := range ranks {
		result[index] = compressed[rank]
	}
	return result
}

func nodeSortKey(node Node) string {
	return strings.ToLower(
		node.Table.Catalog + "\x00" + node.Table.Schema + "\x00" + node.Table.Name,
	)
}

type groupBuilder struct {
	key     string
	label   string
	indexes []int
}

func arrangeNodesWithoutGroups(nodes *[]Node, hasSelfEdge bool) {
	byRank := make(map[int][]int)
	for index := range *nodes {
		node := &(*nodes)[index]
		byRank[node.Rank] = append(byRank[node.Rank], index)
	}
	ranks := make([]int, 0, len(byRank))
	for rank := range byRank {
		ranks = append(ranks, rank)
	}
	sort.Ints(ranks)

	columnX := float64(CanvasPaddingX)
	columnGap := float64(ColumnGap)
	if hasSelfEdge {
		columnGap = float64(SelfLoopColumnGap)
	}
	for _, rank := range ranks {
		indexes := byRank[rank]
		sort.Slice(indexes, func(left, right int) bool {
			return nodeSortKey((*nodes)[indexes[left]]) <
				nodeSortKey((*nodes)[indexes[right]])
		})
		cursorY := float64(CanvasPaddingY)
		for _, nodeIndex := range indexes {
			node := &(*nodes)[nodeIndex]
			node.X = columnX
			node.Y = cursorY
			cursorY += node.Height + NodeGap
		}
		columnX += NodeWidth + columnGap
	}
}

func arrangeNodes(nodes *[]Node, hasSelfEdge bool) []Group {
	byRank := make(map[int][]int)
	for index := range *nodes {
		node := &(*nodes)[index]
		byRank[node.Rank] = append(byRank[node.Rank], index)
	}
	ranks := make([]int, 0, len(byRank))
	for rank := range byRank {
		ranks = append(ranks, rank)
	}
	sort.Ints(ranks)

	columnX := float64(CanvasPaddingX)
	columnGap := float64(ColumnGap)
	if hasSelfEdge {
		columnGap = float64(SelfLoopColumnGap)
	}
	orderedGroups := make([]*groupBuilder, 0)
	for _, rank := range ranks {
		groupMap := make(map[string]*groupBuilder)
		for _, nodeIndex := range byRank[rank] {
			node := &(*nodes)[nodeIndex]
			group := groupMap[node.GroupKey]
			if group == nil {
				group = &groupBuilder{
					key:   node.GroupKey,
					label: node.GroupLabel,
				}
				groupMap[node.GroupKey] = group
			}
			group.indexes = append(group.indexes, nodeIndex)
		}
		groups := make([]*groupBuilder, 0, len(groupMap))
		for _, group := range groupMap {
			groups = append(groups, group)
		}
		sort.Slice(groups, func(left, right int) bool {
			if groups[left].label != groups[right].label {
				return groups[left].label < groups[right].label
			}
			return groups[left].key < groups[right].key
		})
		cursorY := float64(CanvasPaddingY + GroupHeaderSpace)
		for _, group := range groups {
			sort.Slice(group.indexes, func(left, right int) bool {
				return nodeSortKey((*nodes)[group.indexes[left]]) <
					nodeSortKey((*nodes)[group.indexes[right]])
			})
			for _, nodeIndex := range group.indexes {
				node := &(*nodes)[nodeIndex]
				node.X = columnX
				node.Y = cursorY
				cursorY += node.Height + NodeGap
			}
			cursorY += GroupGap - NodeGap
			orderedGroups = append(orderedGroups, group)
		}
		columnX += NodeWidth + columnGap
	}

	groups := make([]Group, 0, len(orderedGroups))
	for _, group := range orderedGroups {
		minX := math.Inf(1)
		minY := math.Inf(1)
		maxX := math.Inf(-1)
		maxY := math.Inf(-1)
		for _, nodeIndex := range group.indexes {
			node := (*nodes)[nodeIndex]
			minX = math.Min(minX, node.X)
			minY = math.Min(minY, node.Y)
			maxX = math.Max(maxX, node.X+node.Width)
			maxY = math.Max(maxY, node.Y+node.Height)
		}
		groups = append(groups, Group{
			Key:         group.key,
			Label:       group.label,
			Left:        minX - 18,
			Top:         minY - GroupHeaderSpace,
			Width:       maxX - minX + 36,
			Height:      maxY - minY + GroupHeaderSpace + 22,
			NodeIndexes: group.indexes,
		})
	}
	return groups
}

func columnAnchorY(node *Node, columnNames []string) float64 {
	if len(node.Visible) == 0 || len(columnNames) == 0 {
		return node.Y + node.Height/2
	}
	for _, requested := range columnNames {
		for index, column := range node.Visible {
			if strings.EqualFold(column.Name, requested) {
				return node.Y + HeaderHeight + ColumnsPadding +
					float64(index)*ColumnHeight + ColumnHeight/2
			}
		}
	}
	return node.Y + node.Height/2
}

func edgePoints(
	source *Node,
	target *Node,
	sourceColumns []string,
	targetColumns []string,
) []Point {
	sourceY := columnAnchorY(source, sourceColumns)
	targetY := columnAnchorY(target, targetColumns)
	if math.Abs(source.X-target.X) < 0.5 &&
		math.Abs(source.Y-target.Y) < 0.5 {
		rightX := source.X + source.Width
		if math.Abs(sourceY-targetY) < 1 {
			centerY := source.Y + source.Height/2
			sourceY = centerY - 12
			targetY = centerY + 12
		}
		loopX := rightX + SelfLoopBulge
		return []Point{
			{X: rightX, Y: sourceY},
			{X: loopX, Y: sourceY},
			{X: loopX, Y: targetY},
			{X: rightX, Y: targetY},
		}
	}
	if target.X >= source.X+source.Width+18 {
		startX := source.X + source.Width
		endX := target.X
		midX := startX + (endX-startX)/2
		if math.Abs(sourceY-targetY) < 1 {
			return []Point{{X: startX, Y: sourceY}, {X: endX, Y: targetY}}
		}
		return []Point{
			{X: startX, Y: sourceY},
			{X: midX, Y: sourceY},
			{X: midX, Y: targetY},
			{X: endX, Y: targetY},
		}
	}
	if target.X+target.Width+18 <= source.X {
		startX := source.X
		endX := target.X + target.Width
		midX := (startX + endX) / 2
		if math.Abs(sourceY-targetY) < 1 {
			return []Point{{X: startX, Y: sourceY}, {X: endX, Y: targetY}}
		}
		return []Point{
			{X: startX, Y: sourceY},
			{X: midX, Y: sourceY},
			{X: midX, Y: targetY},
			{X: endX, Y: targetY},
		}
	}
	startX := source.X + source.Width/2
	endX := target.X + target.Width/2
	if target.Y >= source.Y+source.Height/2 {
		startY := source.Y + source.Height
		endY := target.Y
		midY := (startY + endY) / 2
		return []Point{
			{X: startX, Y: startY},
			{X: startX, Y: midY},
			{X: endX, Y: midY},
			{X: endX, Y: endY},
		}
	}
	startY := source.Y
	endY := target.Y + target.Height
	midY := (startY + endY) / 2
	return []Point{
		{X: startX, Y: startY},
		{X: startX, Y: midY},
		{X: endX, Y: midY},
		{X: endX, Y: endY},
	}
}

func edgeLabelPoint(points []Point) (float64, float64) {
	if len(points) == 0 {
		return 0, 0
	}
	if len(points) == 2 {
		return (points[0].X + points[1].X) / 2,
			(points[0].Y + points[1].Y) / 2
	}
	if len(points) == 4 {
		verticalMiddle := math.Abs(points[1].X-points[2].X) < 0.5 &&
			math.Abs(points[1].Y-points[2].Y) > 0.5
		horizontalMiddle := math.Abs(points[1].Y-points[2].Y) < 0.5 &&
			math.Abs(points[1].X-points[2].X) > 0.5
		if verticalMiddle {
			return points[1].X, (points[1].Y + points[2].Y) / 2
		}
		if horizontalMiddle {
			return (points[1].X + points[2].X) / 2, points[1].Y
		}
	}
	return (points[0].X + points[len(points)-1].X) / 2,
		(points[0].Y + points[len(points)-1].Y) / 2
}

type labelBox struct {
	left   float64
	top    float64
	right  float64
	bottom float64
}

func overlaps(left, right labelBox) bool {
	return left.left < right.right &&
		left.right > right.left &&
		left.top < right.bottom &&
		left.bottom > right.top
}

func placeEdgeLabels(edges []Edge, nodes []Node) {
	placed := make([]labelBox, 0, len(edges))
	order := make([]int, len(edges))
	for index := range edges {
		order[index] = index
	}
	sort.SliceStable(order, func(left, right int) bool {
		a := edges[order[left]]
		b := edges[order[right]]
		if a.LabelY != b.LabelY {
			return a.LabelY < b.LabelY
		}
		if a.LabelX != b.LabelX {
			return a.LabelX < b.LabelX
		}
		return a.Relation.Name < b.Relation.Name
	})
	shiftAxis := func(edge Edge) (float64, float64) {
		if len(edge.Points) == 4 {
			verticalMiddle := math.Abs(edge.Points[1].X-edge.Points[2].X) < 0.5 &&
				math.Abs(edge.Points[1].Y-edge.Points[2].Y) > 0.5
			horizontalMiddle := math.Abs(edge.Points[1].Y-edge.Points[2].Y) < 0.5 &&
				math.Abs(edge.Points[1].X-edge.Points[2].X) > 0.5
			if verticalMiddle {
				return 0, 1
			}
			if horizontalMiddle {
				return 1, 0
			}
		}
		return 0, 1
	}
	offsets := []float64{0, 22, -22, 44, -44, 66, -66, 88, -88}
	for _, index := range order {
		edge := &edges[index]
		labelWidth := math.Min(
			210,
			estimateTextWidth(relationDisplayLabel(edge.Relation), 10),
		) + 14
		const labelHeight = 18.0
		axisX, axisY := shiftAxis(*edge)
		baseX, baseY := edge.LabelX, edge.LabelY
		chosenX, chosenY := baseX, baseY
		for _, offset := range offsets {
			candidateX := baseX + axisX*offset
			candidateY := baseY + axisY*offset
			box := labelBox{
				left:   candidateX - labelWidth/2,
				right:  candidateX + labelWidth/2,
				top:    candidateY - labelHeight/2,
				bottom: candidateY + labelHeight/2,
			}
			collides := false
			for _, previous := range placed {
				if overlaps(box, previous) {
					collides = true
					break
				}
			}
			if !collides {
				for _, node := range nodes {
					nodeBox := labelBox{
						left:   node.X - 2,
						right:  node.X + node.Width + 2,
						top:    node.Y - 2,
						bottom: node.Y + node.Height + 2,
					}
					if overlaps(box, nodeBox) {
						collides = true
						break
					}
				}
			}
			if !collides {
				chosenX, chosenY = candidateX, candidateY
				break
			}
		}
		edge.LabelX = chosenX
		edge.LabelY = chosenY
		placed = append(placed, labelBox{
			left:   chosenX - labelWidth/2,
			right:  chosenX + labelWidth/2,
			top:    chosenY - labelHeight/2,
			bottom: chosenY + labelHeight/2,
		})
	}
}

func roundedPath(points []Point, radius float64) string {
	if len(points) == 0 {
		return ""
	}
	if len(points) == 1 {
		return "M " + formatFloat(points[0].X) + " " + formatFloat(points[0].Y)
	}
	var builder strings.Builder
	builder.WriteString("M ")
	builder.WriteString(formatFloat(points[0].X))
	builder.WriteString(" ")
	builder.WriteString(formatFloat(points[0].Y))
	for index := 1; index < len(points)-1; index++ {
		previous := points[index-1]
		current := points[index]
		next := points[index+1]
		inX, inY := current.X-previous.X, current.Y-previous.Y
		outX, outY := next.X-current.X, next.Y-current.Y
		inLength := math.Hypot(inX, inY)
		outLength := math.Hypot(outX, outY)
		if inLength < 0.5 || outLength < 0.5 {
			builder.WriteString(" L ")
			builder.WriteString(formatFloat(current.X))
			builder.WriteString(" ")
			builder.WriteString(formatFloat(current.Y))
			continue
		}
		cornerRadius := math.Min(radius, math.Min(inLength/2, outLength/2))
		beforeX := current.X - inX/inLength*cornerRadius
		beforeY := current.Y - inY/inLength*cornerRadius
		afterX := current.X + outX/outLength*cornerRadius
		afterY := current.Y + outY/outLength*cornerRadius
		builder.WriteString(" L ")
		builder.WriteString(formatFloat(beforeX))
		builder.WriteString(" ")
		builder.WriteString(formatFloat(beforeY))
		builder.WriteString(" Q ")
		builder.WriteString(formatFloat(current.X))
		builder.WriteString(" ")
		builder.WriteString(formatFloat(current.Y))
		builder.WriteString(" ")
		builder.WriteString(formatFloat(afterX))
		builder.WriteString(" ")
		builder.WriteString(formatFloat(afterY))
	}
	last := points[len(points)-1]
	builder.WriteString(" L ")
	builder.WriteString(formatFloat(last.X))
	builder.WriteString(" ")
	builder.WriteString(formatFloat(last.Y))
	return builder.String()
}

func roundedPoints(points []Point, radius float64) []Point {
	if len(points) <= 2 {
		return append([]Point(nil), points...)
	}
	result := make([]Point, 0, len(points)*4)
	result = append(result, points[0])
	for index := 1; index < len(points)-1; index++ {
		previous := points[index-1]
		current := points[index]
		next := points[index+1]
		inX, inY := current.X-previous.X, current.Y-previous.Y
		outX, outY := next.X-current.X, next.Y-current.Y
		inLength := math.Hypot(inX, inY)
		outLength := math.Hypot(outX, outY)
		if inLength < 0.5 || outLength < 0.5 {
			result = append(result, current)
			continue
		}
		cornerRadius := math.Min(radius, math.Min(inLength/2, outLength/2))
		before := Point{
			X: current.X - inX/inLength*cornerRadius,
			Y: current.Y - inY/inLength*cornerRadius,
		}
		after := Point{
			X: current.X + outX/outLength*cornerRadius,
			Y: current.Y + outY/outLength*cornerRadius,
		}
		result = append(result, before)
		for _, t := range []float64{0.25, 0.5, 0.75} {
			oneMinusT := 1 - t
			result = append(result, Point{
				X: oneMinusT*oneMinusT*before.X +
					2*oneMinusT*t*current.X + t*t*after.X,
				Y: oneMinusT*oneMinusT*before.Y +
					2*oneMinusT*t*current.Y + t*t*after.Y,
			})
		}
		result = append(result, after)
	}
	result = append(result, points[len(points)-1])
	return result
}

func layoutBounds(
	groups []Group,
	nodes []Node,
	edges []Edge,
	hasSelfEdge bool,
) (float64, float64, float64, float64) {
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	if len(groups) > 0 {
		for _, group := range groups {
			minX = math.Min(minX, group.Left)
			minY = math.Min(minY, group.Top)
			maxX = math.Max(maxX, group.Left+group.Width)
			maxY = math.Max(maxY, group.Top+group.Height)
		}
	} else {
		for _, node := range nodes {
			minX = math.Min(minX, node.X)
			minY = math.Min(minY, node.Y)
			maxX = math.Max(maxX, node.X+node.Width)
			maxY = math.Max(maxY, node.Y+node.Height)
		}
	}
	const labelHeight = 18.0
	for _, edge := range edges {
		labelWidth := math.Min(
			210,
			estimateTextWidth(relationDisplayLabel(edge.Relation), 10),
		) + 14
		minX = math.Min(minX, edge.LabelX-labelWidth/2)
		maxX = math.Max(maxX, edge.LabelX+labelWidth/2)
		minY = math.Min(minY, edge.LabelY-labelHeight/2)
		maxY = math.Max(maxY, edge.LabelY+labelHeight/2)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 800, 600
	}
	minX -= 28
	minY -= 28
	maxX += 28
	if hasSelfEdge {
		maxX += SelfLoopLabelSpace
	}
	maxY += 28
	if maxX-minX < 640 {
		maxX = minX + 640
	}
	if maxY-minY < 480 {
		maxY = minY + 480
	}
	return minX, minY, maxX, maxY
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64)
}

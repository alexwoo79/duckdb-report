package erdiagram

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

func testGraph() Graph {
	customers := model.TableRef{
		Catalog: "sales", Schema: "main", Name: "customers", Type: "BASE TABLE",
	}
	orders := model.TableRef{
		Catalog: "sales", Schema: "main", Name: "orders", Type: "BASE TABLE",
	}
	orderItems := model.TableRef{
		Catalog: "sales", Schema: "main", Name: "order_details", Type: "BASE TABLE",
	}
	return Graph{
		Title: "sales ER Diagram",
		Nodes: []NodeInput{
			{
				Table: customers,
				Columns: []model.ColumnRef{
					{Name: "id", Type: "BIGINT"},
					{Name: "name", Type: "VARCHAR"},
				},
				KeyColumns: []string{"id"},
			},
			{
				Table: orders,
				Columns: []model.ColumnRef{
					{Name: "id", Type: "BIGINT"},
					{Name: "customer_id", Type: "BIGINT"},
					{Name: "total", Type: "DECIMAL(18,2)"},
				},
				KeyColumns: []string{"id"},
			},
			{
				Table: orderItems,
				Columns: []model.ColumnRef{
					{Name: "id", Type: "BIGINT"},
					{Name: "order_id", Type: "BIGINT"},
					{Name: "quantity", Type: "INTEGER"},
				},
				KeyColumns: []string{"id"},
			},
		},
		Relations: []model.TableRelation{
			{
				Name:          "customer relation",
				Source:        customers,
				SourceColumns: []string{"id"},
				Target:        orders,
				TargetColumns: []string{"customer_id"},
			},
			{
				Name:          "order item relation",
				Source:        orderItems,
				SourceColumns: []string{"order_id"},
				Target:        orders,
				TargetColumns: []string{"id"},
			},
		},
	}
}

func TestBuildArrangesGroupsWithoutOverlap(t *testing.T) {
	t.Parallel()
	theme, err := ThemeByName("dark")
	if err != nil {
		t.Fatal(err)
	}
	layout := Build(testGraph(), theme)
	if len(layout.Nodes) != 3 || len(layout.Edges) != 2 {
		t.Fatalf(
			"layout nodes/edges = %d/%d",
			len(layout.Nodes),
			len(layout.Edges),
		)
	}
	if len(layout.Groups) != 3 {
		t.Fatalf("layout groups = %#v", layout.Groups)
	}
	// customers and order_items share rank 0 but belong to different groups.
	var firstGroup, secondGroup *Group
	for index := range layout.Groups {
		if layout.Groups[index].Label == "基础表" {
			firstGroup = &layout.Groups[index]
		}
		if layout.Groups[index].Label == "采集层" {
			secondGroup = &layout.Groups[index]
		}
	}
	if firstGroup == nil || secondGroup == nil {
		t.Fatalf("expected groups missing: %#v", layout.Groups)
	}
	gap := maxFloat(firstGroup.Top, secondGroup.Top) -
		minFloat(firstGroup.Top+firstGroup.Height, secondGroup.Top+secondGroup.Height)
	if gap <= 4 {
		t.Fatalf("same-column groups overlap: gap = %.2f", gap)
	}
	for _, node := range layout.Nodes {
		if node.Height <= HeaderHeight || node.Width != NodeWidth {
			t.Fatalf("node dimensions = %#v", node)
		}
	}
}

func TestBuildHidesGroupsWhenRequested(t *testing.T) {
	t.Parallel()
	theme, err := ThemeByName("dark")
	if err != nil {
		t.Fatal(err)
	}
	graph := testGraph()
	graph.HideGroups = true
	layout := Build(graph, theme)
	if len(layout.Groups) != 0 {
		t.Fatalf("layout groups = %#v", layout.Groups)
	}
	var customers, orderItems *Node
	for index := range layout.Nodes {
		switch layout.Nodes[index].Table.Name {
		case "customers":
			customers = &layout.Nodes[index]
		case "order_details":
			orderItems = &layout.Nodes[index]
		}
	}
	if customers == nil || orderItems == nil {
		t.Fatalf("expected nodes missing: %#v", layout.Nodes)
	}
	wantY := customers.Y + customers.Height + NodeGap
	if orderItems.X != customers.X || orderItems.Y != wantY {
		t.Fatalf(
			"field-view node positions = customers(%v,%v) order_items(%v,%v), want same x and y=%v",
			customers.X,
			customers.Y,
			orderItems.X,
			orderItems.Y,
			wantY,
		)
	}
}

func TestBuildBoundsIncludeEdgeLabels(t *testing.T) {
	t.Parallel()
	theme, err := ThemeByName("dark")
	if err != nil {
		t.Fatal(err)
	}
	graph := testGraph()
	graph.HideGroups = true
	customers := graph.Nodes[0].Table
	orders := graph.Nodes[1].Table
	for index := 0; index < 9; index++ {
		graph.Relations = append(graph.Relations, model.TableRelation{
			Name:          fmt.Sprintf("relation_%d", index),
			Source:        customers,
			SourceColumns: []string{"id"},
			Target:        orders,
			TargetColumns: []string{"id"},
		})
	}

	layout := Build(graph, theme)
	if len(layout.Edges) < 9 {
		t.Fatalf("layout edges = %d, want at least 9", len(layout.Edges))
	}
	for _, edge := range layout.Edges {
		labelWidth := estimateTextWidth(
			relationDisplayLabel(edge.Relation),
			10,
		)
		if labelWidth > 210 {
			labelWidth = 210
		}
		labelWidth += 14
		left := edge.LabelX - labelWidth/2
		right := edge.LabelX + labelWidth/2
		top := edge.LabelY - 9
		bottom := edge.LabelY + 9
		if left < layout.MinX ||
			right > layout.MinX+layout.Width ||
			top < layout.MinY ||
			bottom > layout.MinY+layout.Height {
			t.Fatalf(
				"edge label %q box (%.2f,%.2f)-(%.2f,%.2f) outside layout (%.2f,%.2f)-(%.2f,%.2f)",
				edge.Relation.Name,
				left,
				top,
				right,
				bottom,
				layout.MinX,
				layout.MinY,
				layout.MinX+layout.Width,
				layout.MinY+layout.Height,
			)
		}
	}
}

func TestBuildRoutesSelfRelationOutsideNode(t *testing.T) {
	t.Parallel()
	theme, err := ThemeByName("dark")
	if err != nil {
		t.Fatal(err)
	}
	departments := model.TableRef{
		Catalog: "sales", Schema: "main", Name: "departments", Type: "BASE TABLE",
	}
	layout := Build(Graph{
		Title: "departments ER Diagram",
		Nodes: []NodeInput{
			{
				Table: departments,
				Columns: []model.ColumnRef{
					{Name: "id", Type: "BIGINT"},
					{Name: "parent_id", Type: "BIGINT"},
				},
				KeyColumns: []string{"id"},
			},
		},
		Relations: []model.TableRelation{
			{
				Name:          "departments_parent_id_id_fkey",
				Label:         "parent_id",
				Cardinality:   "N:0..1",
				Source:        departments,
				SourceColumns: []string{"parent_id"},
				Target:        departments,
				TargetColumns: []string{"id"},
			},
		},
	}, theme)
	if len(layout.Nodes) != 1 || len(layout.Edges) != 1 {
		t.Fatalf(
			"layout nodes/edges = %d/%d",
			len(layout.Nodes),
			len(layout.Edges),
		)
	}
	node := layout.Nodes[0]
	edge := layout.Edges[0]
	if len(edge.Points) != 4 {
		t.Fatalf("self relation points = %#v", edge.Points)
	}
	rightX := node.X + node.Width
	if edge.Points[0].X != rightX ||
		edge.Points[3].X != rightX ||
		edge.Points[1].X <= rightX ||
		edge.Points[2].X != edge.Points[1].X {
		t.Fatalf("self relation route = %#v", edge.Points)
	}
	if edge.LabelX <= rightX {
		t.Fatalf("self relation labelX = %.2f, right edge = %.2f", edge.LabelX, rightX)
	}
}

func TestRelationDisplayLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		relation model.TableRelation
		want     string
	}{
		{
			name: "prefers short label with cardinality",
			relation: model.TableRelation{
				Name:        "orders_customer_id_customer_id_fkey",
				Label:       "customer_id",
				Cardinality: "N:1",
			},
			want: "customer_id · N:1",
		},
		{
			name: "falls back to raw relation name",
			relation: model.TableRelation{
				Name: "加载",
			},
			want: "加载",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := relationDisplayLabel(test.relation); got != test.want {
				t.Fatalf("relationDisplayLabel() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestEdgeColorKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		key  string
		want string
	}{
		{
			name: "reviewer is not treated as view",
			key:  "fk_project_reviewer_employee_id_employee_id_fkey",
			want: "fk",
		},
		{
			name: "view token",
			key:  "view_active_contracts",
			want: "view",
		},
		{
			name: "summary token",
			key:  "monthly_summary",
			want: "agg",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := edgeColorKey(test.key); got != test.want {
				t.Fatalf("edgeColorKey(%q) = %q, want %q", test.key, got, test.want)
			}
		})
	}

	first := foreignKeyColorKey("projects")
	second := foreignKeyColorKey("projects")
	if first != second || !strings.HasPrefix(first, "fk-") {
		t.Fatalf("foreignKeyColorKey() = %q / %q", first, second)
	}
}

func TestCardinalityMarkers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		value     string
		wantStart string
		wantEnd   string
		wantOK    bool
	}{
		{
			name:      "many to one",
			value:     "N:1",
			wantStart: "many",
			wantEnd:   "one",
			wantOK:    true,
		},
		{
			name:      "optional one to zero many",
			value:     "0..1:0..N",
			wantStart: "zero-one",
			wantEnd:   "zero-many",
			wantOK:    true,
		},
		{
			name:      "invalid",
			value:     "unknown",
			wantStart: "",
			wantEnd:   "",
			wantOK:    false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start, end, ok := cardinalityMarkerPair(test.value)
			if start != test.wantStart ||
				end != test.wantEnd ||
				ok != test.wantOK {
				t.Fatalf(
					"cardinalityMarkerPair(%q) = %q, %q, %v",
					test.value,
					start,
					end,
					ok,
				)
			}
		})
	}
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

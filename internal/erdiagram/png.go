package erdiagram

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"strings"

	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

var defaultMonoFontCandidates = []string{
	"/System/Library/Fonts/SFNSMono.ttf",
	"/System/Library/Fonts/Menlo.ttc",
	"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
	"/usr/share/fonts/truetype/liberation2/LiberationMono-Regular.ttf",
	"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
	`C:\Windows\Fonts\CascadiaMono.ttf`,
	`C:\Windows\Fonts\consola.ttf`,
}

var defaultFallbackFontCandidates = []string{
	"/System/Library/Fonts/Hiragino Sans GB.ttc",
	"/System/Library/Fonts/STHeiti Light.ttc",
	"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
	"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
	"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
	"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
	"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	`C:\Windows\Fonts\msyh.ttc`,
	`C:\Windows\Fonts\simhei.ttf`,
	`C:\Windows\Fonts\simsun.ttc`,
	`C:\Windows\Fonts\arial.ttf`,
}

type pngFontFaceKey struct {
	fallback bool
	size     int
}

type pngRenderer struct {
	layout       Layout
	theme        Theme
	scale        float64
	img          *image.RGBA
	width        int
	height       int
	font         *sfnt.Font
	fallbackFont *sfnt.Font
	faces        map[pngFontFaceKey]xfont.Face
}

// PNG renders layout as a raster PNG image. A non-positive scale uses 2, and
// scales are clamped to the range 0.5 through 4. fontPath optionally selects the
// primary font; otherwise platform defaults and a fallback font are searched.
// It returns an error if fonts cannot be loaded, the scaled image exceeds
// 16384 pixels on either side, or PNG encoding fails.
func PNG(layout Layout, scale float64, fontPath string) ([]byte, error) {
	if scale <= 0 {
		scale = 2
	}
	scale = math.Min(4, math.Max(0.5, scale))
	font, fallbackFont, err := loadDiagramFonts(fontPath)
	if err != nil {
		return nil, err
	}
	width := int(math.Ceil(layout.Width * scale))
	height := int(math.Ceil(layout.Height * scale))
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 {
		return nil, fmt.Errorf(
			"er diagram image size %dx%d is outside supported range",
			width,
			height,
		)
	}
	renderer := &pngRenderer{
		layout:       layout,
		theme:        layout.Theme,
		scale:        scale,
		img:          image.NewRGBA(image.Rect(0, 0, width, height)),
		width:        width,
		height:       height,
		font:         font,
		fallbackFont: fallbackFont,
		faces:        make(map[pngFontFaceKey]xfont.Face),
	}
	renderer.render()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, renderer.img); err != nil {
		return nil, fmt.Errorf("encode er diagram png: %w", err)
	}
	return buffer.Bytes(), nil
}

func loadDiagramFonts(fontPath string) (*sfnt.Font, *sfnt.Font, error) {
	if explicit := strings.TrimSpace(fontPath); explicit != "" {
		font, err := loadFirstDiagramFont([]string{explicit})
		if err != nil {
			return nil, nil, fmt.Errorf(
				"load er diagram font %q: unsupported or unreadable font",
				explicit,
			)
		}
		fallback, _ := loadFirstDiagramFont(defaultFallbackFontCandidates)
		return font, fallback, nil
	}

	candidates := make([]string, 0, len(defaultMonoFontCandidates)+2)
	if env := strings.TrimSpace(os.Getenv("DUCKDB_REPORT_ER_FONT")); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates, defaultMonoFontCandidates...)
	candidates = append(candidates, defaultFallbackFontCandidates...)
	font, err := loadFirstDiagramFont(candidates)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"no usable font found for PNG export; pass --font <path.ttf|ttc> or set DUCKDB_REPORT_ER_FONT",
		)
	}
	fallback, _ := loadFirstDiagramFont(defaultFallbackFontCandidates)
	return font, fallback, nil
}

func loadFirstDiagramFont(candidates []string) (*sfnt.Font, error) {
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		collection, err := opentype.ParseCollection(data)
		if err != nil || collection.NumFonts() == 0 {
			continue
		}
		font, err := collection.Font(0)
		if err == nil {
			return font, nil
		}
	}
	return nil, fmt.Errorf("no usable font found")
}

func (r *pngRenderer) toX(value float64) float64 {
	return (value - r.layout.MinX) * r.scale
}

func (r *pngRenderer) toY(value float64) float64 {
	return (value - r.layout.MinY) * r.scale
}

func (r *pngRenderer) face(
	size float64,
	fallback bool,
) (xfont.Face, error) {
	pixelSize := size * r.scale
	key := pngFontFaceKey{
		fallback: fallback,
		size:     int(math.Round(pixelSize * 100)),
	}
	if face, ok := r.faces[key]; ok {
		return face, nil
	}
	font := r.font
	if fallback {
		font = r.fallbackFont
	}
	if font == nil {
		return nil, fmt.Errorf("er diagram fallback font is unavailable")
	}
	face, err := opentype.NewFace(font, &opentype.FaceOptions{
		Size:    pixelSize,
		DPI:     72,
		Hinting: xfont.HintingNone,
	})
	if err != nil {
		return nil, fmt.Errorf("create er diagram font face: %w", err)
	}
	r.faces[key] = face
	return face, nil
}

func (r *pngRenderer) render() {
	draw.Draw(
		r.img,
		r.img.Bounds(),
		image.NewUniform(r.theme.Background),
		image.Point{},
		draw.Src,
	)
	r.drawDotGrid()
	for _, group := range r.layout.Groups {
		r.drawGroup(group)
	}
	for _, edge := range r.layout.Edges {
		r.drawEdge(edge)
	}
	for _, edge := range r.layout.Edges {
		r.drawEdgeLabel(edge)
	}
	for _, node := range r.layout.Nodes {
		r.drawNode(node)
	}
}

func (r *pngRenderer) drawDotGrid() {
	step := 22 * r.scale
	if step < 4 {
		return
	}
	for y := step / 2; y < float64(r.height); y += step {
		for x := step / 2; x < float64(r.width); x += step {
			r.blendPixel(int(math.Round(x)), int(math.Round(y)), r.theme.Grid)
		}
	}
}

func (r *pngRenderer) blendPixel(x, y int, value color.RGBA) {
	if x < 0 || y < 0 || x >= r.width || y >= r.height || value.A == 0 {
		return
	}
	index := r.img.PixOffset(x, y)
	source := premultiplyColor(value)
	keep := 1 - float64(source.A)/255
	channel := func(sourceChannel, destination uint8) uint8 {
		return uint8(math.Round(float64(sourceChannel) + float64(destination)*keep))
	}
	r.img.Pix[index] = channel(source.R, r.img.Pix[index])
	r.img.Pix[index+1] = channel(source.G, r.img.Pix[index+1])
	r.img.Pix[index+2] = channel(source.B, r.img.Pix[index+2])
	r.img.Pix[index+3] = uint8(math.Round(
		float64(source.A) + float64(r.img.Pix[index+3])*keep,
	))
}

func (r *pngRenderer) rasterize(
	minWorldX, minWorldY, maxWorldX, maxWorldY float64,
	fill color.RGBA,
	drawPath func(raster *vector.Rasterizer, x, y float64),
) {
	if fill.A == 0 {
		return
	}
	fill = premultiplyColor(fill)
	minX := int(math.Floor(r.toX(minWorldX))) - 2
	minY := int(math.Floor(r.toY(minWorldY))) - 2
	maxX := int(math.Ceil(r.toX(maxWorldX))) + 2
	maxY := int(math.Ceil(r.toY(maxWorldY))) + 2
	minX = clampInt(minX, 0, r.width)
	minY = clampInt(minY, 0, r.height)
	maxX = clampInt(maxX, 0, r.width)
	maxY = clampInt(maxY, 0, r.height)
	if maxX <= minX || maxY <= minY {
		return
	}
	width := maxX - minX
	height := maxY - minY
	layer := image.NewRGBA(image.Rect(0, 0, width, height))
	raster := vector.NewRasterizer(width, height)
	drawPath(
		raster,
		-float64(minX),
		-float64(minY),
	)
	raster.Draw(layer, layer.Bounds(), image.NewUniform(fill), image.Point{})
	draw.Draw(
		r.img,
		image.Rect(minX, minY, maxX, maxY),
		layer,
		image.Point{},
		draw.Over,
	)
}

func (r *pngRenderer) fillRect(x, y, width, height float64, fill color.RGBA) {
	r.rasterize(x, y, x+width, y+height, fill,
		func(raster *vector.Rasterizer, offsetX, offsetY float64) {
			x0 := r.toX(x) + offsetX
			y0 := r.toY(y) + offsetY
			x1 := r.toX(x+width) + offsetX
			y1 := r.toY(y+height) + offsetY
			raster.MoveTo(float32(x0), float32(y0))
			raster.LineTo(float32(x1), float32(y0))
			raster.LineTo(float32(x1), float32(y1))
			raster.LineTo(float32(x0), float32(y1))
			raster.ClosePath()
		})
}

func (r *pngRenderer) fillRoundedRect(
	x, y, width, height, radius float64,
	fill color.RGBA,
) {
	r.rasterize(x, y, x+width, y+height, fill,
		func(raster *vector.Rasterizer, offsetX, offsetY float64) {
			x0 := r.toX(x) + offsetX
			y0 := r.toY(y) + offsetY
			x1 := r.toX(x+width) + offsetX
			y1 := r.toY(y+height) + offsetY
			rad := radius * r.scale
			rad = math.Min(rad, math.Min((x1-x0)/2, (y1-y0)/2))
			raster.MoveTo(float32(x0+rad), float32(y0))
			raster.LineTo(float32(x1-rad), float32(y0))
			raster.QuadTo(float32(x1), float32(y0), float32(x1), float32(y0+rad))
			raster.LineTo(float32(x1), float32(y1-rad))
			raster.QuadTo(float32(x1), float32(y1), float32(x1-rad), float32(y1))
			raster.LineTo(float32(x0+rad), float32(y1))
			raster.QuadTo(float32(x0), float32(y1), float32(x0), float32(y1-rad))
			raster.LineTo(float32(x0), float32(y0+rad))
			raster.QuadTo(float32(x0), float32(y0), float32(x0+rad), float32(y0))
			raster.ClosePath()
		})
}

func (r *pngRenderer) fillHeader(
	x, y, width, height, radius float64,
	fill color.RGBA,
) {
	r.rasterize(x, y, x+width, y+height, fill,
		func(raster *vector.Rasterizer, offsetX, offsetY float64) {
			x0 := r.toX(x) + offsetX
			y0 := r.toY(y) + offsetY
			x1 := r.toX(x+width) + offsetX
			y1 := r.toY(y+height) + offsetY
			rad := radius * r.scale
			rad = math.Min(rad, math.Min((x1-x0)/2, (y1-y0)/2))
			raster.MoveTo(float32(x0+rad), float32(y0))
			raster.LineTo(float32(x1-rad), float32(y0))
			raster.QuadTo(float32(x1), float32(y0), float32(x1), float32(y0+rad))
			raster.LineTo(float32(x1), float32(y1))
			raster.LineTo(float32(x0), float32(y1))
			raster.LineTo(float32(x0), float32(y0+rad))
			raster.QuadTo(float32(x0), float32(y0), float32(x0+rad), float32(y0))
			raster.ClosePath()
		})
}

func (r *pngRenderer) fillCircle(
	x, y, radius float64,
	fill color.RGBA,
) {
	r.rasterize(x-radius, y-radius, x+radius, y+radius, fill,
		func(raster *vector.Rasterizer, offsetX, offsetY float64) {
			cx := r.toX(x) + offsetX
			cy := r.toY(y) + offsetY
			rad := radius * r.scale
			const segments = 16
			for index := 0; index < segments; index++ {
				angle := 2 * math.Pi * float64(index) / segments
				px := cx + rad*math.Cos(angle)
				py := cy + rad*math.Sin(angle)
				if index == 0 {
					raster.MoveTo(float32(px), float32(py))
				} else {
					raster.LineTo(float32(px), float32(py))
				}
			}
			raster.ClosePath()
		})
}

func (r *pngRenderer) strokeCircle(
	x, y, radius, thickness float64,
	stroke color.RGBA,
) {
	const segments = 20
	for index := 0; index < segments; index++ {
		a0 := 2 * math.Pi * float64(index) / segments
		a1 := 2 * math.Pi * float64(index+1) / segments
		p0 := Point{X: x + radius*math.Cos(a0), Y: y + radius*math.Sin(a0)}
		p1 := Point{X: x + radius*math.Cos(a1), Y: y + radius*math.Sin(a1)}
		r.drawSegment(p0, p1, thickness, stroke)
	}
}

func (r *pngRenderer) fillPolygon(points []Point, fill color.RGBA) {
	if len(points) < 3 {
		return
	}
	minX, minY := points[0].X, points[0].Y
	maxX, maxY := points[0].X, points[0].Y
	for _, point := range points[1:] {
		minX = math.Min(minX, point.X)
		minY = math.Min(minY, point.Y)
		maxX = math.Max(maxX, point.X)
		maxY = math.Max(maxY, point.Y)
	}
	r.rasterize(minX, minY, maxX, maxY, fill,
		func(raster *vector.Rasterizer, offsetX, offsetY float64) {
			for index, point := range points {
				px := r.toX(point.X) + offsetX
				py := r.toY(point.Y) + offsetY
				if index == 0 {
					raster.MoveTo(float32(px), float32(py))
				} else {
					raster.LineTo(float32(px), float32(py))
				}
			}
			raster.ClosePath()
		})
}

func (r *pngRenderer) drawSegment(
	start, end Point,
	width float64,
	stroke color.RGBA,
) {
	dx, dy := end.X-start.X, end.Y-start.Y
	length := math.Hypot(dx, dy)
	if length < 0.05 {
		return
	}
	halfWidth := width / 2
	nx, ny := -dy/length*halfWidth, dx/length*halfWidth
	r.fillPolygon([]Point{
		{X: start.X + nx, Y: start.Y + ny},
		{X: end.X + nx, Y: end.Y + ny},
		{X: end.X - nx, Y: end.Y - ny},
		{X: start.X - nx, Y: start.Y - ny},
	}, stroke)
}

func (r *pngRenderer) drawPolyline(
	points []Point,
	width float64,
	stroke color.RGBA,
) {
	if len(points) < 2 {
		return
	}
	for index := 0; index < len(points)-1; index++ {
		r.drawSegment(points[index], points[index+1], width, stroke)
	}
	for _, point := range points {
		r.fillCircle(point.X, point.Y, width/2, stroke)
	}
}

func (r *pngRenderer) drawText(
	text string,
	x, y, size float64,
	value color.RGBA,
	anchor string,
) {
	if text == "" {
		return
	}
	width := r.textWidth(text, size)
	xPixels := r.toX(x)
	switch anchor {
	case "middle":
		xPixels -= float64(width) / 2
	case "end":
		xPixels -= float64(width)
	}
	source := image.NewUniform(premultiplyColor(value))
	pen := fixed.Int26_6(int(math.Round(xPixels * 64)))
	baseline := fixed.I(int(math.Round(r.toY(y))))
	for _, glyph := range text {
		face, err := r.faceForRune(glyph, size)
		if err != nil {
			continue
		}
		part := string(glyph)
		drawer := xfont.Drawer{
			Dst:  r.img,
			Src:  source,
			Face: face,
			Dot:  fixed.Point26_6{X: pen, Y: baseline},
		}
		drawer.DrawString(part)
		pen += xfont.MeasureString(face, part)
	}
}

func (r *pngRenderer) measureText(text string, size float64) float64 {
	return float64(r.textWidth(text, size))
}

func (r *pngRenderer) textWidth(text string, size float64) int {
	width := fixed.Int26_6(0)
	for _, glyph := range text {
		face, err := r.faceForRune(glyph, size)
		if err != nil {
			continue
		}
		width += xfont.MeasureString(face, string(glyph))
	}
	return width.Ceil()
}

func (r *pngRenderer) faceForRune(
	glyph rune,
	size float64,
) (xfont.Face, error) {
	if r.font != nil && r.fallbackFont != nil {
		var buffer sfnt.Buffer
		index, err := r.font.GlyphIndex(&buffer, glyph)
		if err != nil || index == 0 {
			return r.face(size, true)
		}
	}
	return r.face(size, false)
}

func (r *pngRenderer) drawGroup(group Group) {
	r.fillRoundedRect(
		group.Left,
		group.Top,
		group.Width,
		group.Height,
		16,
		withAlpha(group.Accent, 0.07),
	)
	border := withAlpha(group.Accent, 0.42)
	r.drawSegment(
		Point{X: group.Left + 16, Y: group.Top},
		Point{X: group.Left + group.Width - 16, Y: group.Top},
		1.2,
		border,
	)
	r.drawSegment(
		Point{X: group.Left + 16, Y: group.Top + group.Height},
		Point{X: group.Left + group.Width - 16, Y: group.Top + group.Height},
		1.2,
		border,
	)
	r.drawSegment(
		Point{X: group.Left, Y: group.Top + 16},
		Point{X: group.Left, Y: group.Top + group.Height - 16},
		1.2,
		border,
	)
	r.drawSegment(
		Point{X: group.Left + group.Width, Y: group.Top + 16},
		Point{X: group.Left + group.Width, Y: group.Top + group.Height - 16},
		1.2,
		border,
	)

	label := truncateText(group.Label, math.Max(40, group.Width-54), 10)
	labelWidth := estimateTextWidth(label, 10) + 22
	labelX := group.Left + 14
	labelY := group.Top + 10
	r.fillRoundedRect(
		labelX,
		labelY,
		labelWidth,
		20,
		10,
		withAlpha(group.Accent, 0.55),
	)
	r.fillRoundedRect(
		labelX+1,
		labelY+1,
		labelWidth-2,
		18,
		9,
		r.theme.Panel,
	)
	r.drawText(label, labelX+11, labelY+13.5, 10, group.Accent, "start")
}

func (r *pngRenderer) drawEdge(edge Edge) {
	stroke := edgeColor(r.theme, edge.ColorKey)
	r.drawPolyline(edge.RoundedPoints, 1.55, stroke)
	if len(edge.Points) < 2 {
		return
	}
	start := edge.Points[0]
	end := edge.Points[len(edge.Points)-1]
	startMarker, endMarker, hasCardinality := edgeCardinalityMarkers(edge)
	if hasCardinality {
		if outward, ok := unitVector(start, edge.Points[1]); ok {
			r.drawCardinalityMarker(start, outward, startMarker, stroke)
		}
		if outward, ok := unitVector(
			end,
			edge.Points[len(edge.Points)-2],
		); ok {
			r.drawCardinalityMarker(end, outward, endMarker, stroke)
		}
		return
	}

	r.fillCircle(start.X, start.Y, 2.8, stroke)
	previous := edge.Points[len(edge.Points)-2]
	dx, dy := end.X-previous.X, end.Y-previous.Y
	length := math.Hypot(dx, dy)
	if length > 0.1 {
		ux, uy := dx/length, dy/length
		baseX := end.X - ux*8
		baseY := end.Y - uy*8
		nx, ny := -uy*4, ux*4
		r.fillPolygon([]Point{
			end,
			{X: baseX + nx, Y: baseY + ny},
			{X: baseX - nx, Y: baseY - ny},
		}, stroke)
	}
}

func unitVector(from, to Point) (Point, bool) {
	dx, dy := to.X-from.X, to.Y-from.Y
	length := math.Hypot(dx, dy)
	if length < 0.1 {
		return Point{}, false
	}
	return Point{X: dx / length, Y: dy / length}, true
}

func (r *pngRenderer) drawCardinalityMarker(
	endpoint, outward Point,
	kind string,
	stroke color.RGBA,
) {
	perpendicular := Point{X: -outward.Y, Y: outward.X}
	at := func(distance, offset float64) Point {
		return Point{
			X: endpoint.X +
				outward.X*distance + perpendicular.X*offset,
			Y: endpoint.Y +
				outward.Y*distance + perpendicular.Y*offset,
		}
	}
	drawFoot := func(apexDistance float64) {
		apex := at(apexDistance, 0)
		for _, offset := range []float64{-5, 0, 5} {
			r.drawSegment(apex, at(0, offset), 1.45, stroke)
		}
	}
	drawBar := func(distance float64) {
		r.drawSegment(
			at(distance, -5),
			at(distance, 5),
			1.45,
			stroke,
		)
	}
	drawRing := func(distance, radius float64) {
		center := at(distance, 0)
		const segments = 20
		for index := 0; index < segments; index++ {
			a1 := float64(index) / segments * 2 * math.Pi
			a2 := float64(index+1) / segments * 2 * math.Pi
			r.drawSegment(
				Point{
					X: center.X + math.Cos(a1)*radius,
					Y: center.Y + math.Sin(a1)*radius,
				},
				Point{
					X: center.X + math.Cos(a2)*radius,
					Y: center.Y + math.Sin(a2)*radius,
				},
				1.25,
				stroke,
			)
		}
	}

	switch kind {
	case "many":
		drawFoot(11)
	case "one":
		drawBar(3)
	case "zero-one":
		drawRing(8.5, 2.4)
		drawBar(3)
	case "zero-many":
		drawRing(11, 2.2)
		drawFoot(6.5)
	case "one-many":
		drawBar(10)
		drawFoot(6)
	}
}

func (r *pngRenderer) drawEdgeLabel(edge Edge) {
	colorValue := edgeColor(r.theme, edge.ColorKey)
	label := truncateText(relationDisplayLabel(edge.Relation), 210, 10)
	labelWidth := r.measureText(label, 10)/r.scale + 14
	labelHeight := 18.0
	x := edge.LabelX - labelWidth/2
	y := edge.LabelY - labelHeight/2
	r.fillRoundedRect(x, y, labelWidth, labelHeight, 9, withAlpha(colorValue, 0.5))
	r.fillRoundedRect(x+1, y+1, labelWidth-2, labelHeight-2, 8, r.theme.Panel)
	r.drawText(label, edge.LabelX, edge.LabelY+3.5, 10, r.theme.Text, "middle")
}

func (r *pngRenderer) drawNode(node Node) {
	selected := r.layout.SelectedTable != nil &&
		TableKey(normalizeRef(*r.layout.SelectedTable)) == TableKey(node.Table)
	border := r.theme.BorderStrong
	borderWidth := 1.0
	if selected {
		border = r.theme.Orange
		borderWidth = 2
	}
	r.fillRoundedRect(
		node.X,
		node.Y,
		node.Width,
		node.Height,
		11,
		border,
	)
	r.fillRoundedRect(
		node.X+borderWidth,
		node.Y+borderWidth,
		node.Width-borderWidth*2,
		node.Height-borderWidth*2,
		10,
		r.theme.Panel,
	)
	headerFill := mixColor(r.theme.Panel, r.theme.Panel3, 0.62)
	r.fillHeader(node.X+borderWidth, node.Y+borderWidth, node.Width-borderWidth*2, HeaderHeight, 10, headerFill)
	r.drawSegment(
		Point{X: node.X, Y: node.Y + HeaderHeight},
		Point{X: node.X + node.Width, Y: node.Y + HeaderHeight},
		1,
		r.theme.Border,
	)

	kindLabel := nodeKindLabel(node.Table.Type, node.External)
	kindText := truncateText(kindLabel, 86, 9)
	kindWidth := estimateTextWidth(kindText, 9) + 10
	kindX := node.X + 10
	kindY := node.Y + (HeaderHeight-16)/2
	kindColor := r.theme.Subtle
	if strings.Contains(strings.ToUpper(kindLabel), "VIEW") {
		kindColor = r.theme.Blue
	} else if node.External {
		kindColor = r.theme.Teal
	}
	r.fillRoundedRect(kindX, kindY, kindWidth, 16, 4, withAlpha(kindColor, 0.45))
	r.fillRoundedRect(kindX+1, kindY+1, kindWidth-2, 14, 3, r.theme.Panel)
	r.drawText(kindText, kindX+5, kindY+10.15, 9, kindColor, "start")

	nameX := kindX + kindWidth + 8
	name := truncateText(
		node.Table.Name,
		math.Max(30, node.Width-(nameX-node.X)-10),
		12.5,
	)
	r.drawText(name, nameX, node.Y+HeaderHeight/2+4.4, 12.5, r.theme.Text, "start")

	for columnIndex, column := range node.Visible {
		rowY := node.Y + HeaderHeight + ColumnsPadding +
			float64(columnIndex)*ColumnHeight
		rowCenter := rowY + ColumnHeight/2
		if column.IsKey {
			r.fillRect(node.X, rowY, node.Width, ColumnHeight, withAlpha(r.theme.Orange, 0.08))
		} else if column.IsRelevant {
			r.fillRect(node.X, rowY, node.Width, ColumnHeight, withAlpha(r.theme.Blue, 0.09))
		}
		if column.IsKey {
			r.strokeCircle(node.X+10, rowCenter, 2.6, 1.4, r.theme.Orange)
			r.drawSegment(
				Point{X: node.X + 13, Y: rowCenter},
				Point{X: node.X + 19, Y: rowCenter},
				1.4,
				r.theme.Orange,
			)
			r.drawSegment(
				Point{X: node.X + 17, Y: rowCenter},
				Point{X: node.X + 17, Y: rowCenter + 2},
				1.4,
				r.theme.Orange,
			)
		} else {
			glyph := "•"
			glyphColor := r.theme.Subtle
			if column.Type != "" {
				glyph = columnTypeGlyph(column.Type)
				glyphColor = columnTypeColor(r.theme, column.Type)
			}
			r.drawText(glyph, node.X+10, rowCenter+3.5, 10, glyphColor, "start")
		}
		typeText := ""
		typeWidth := 0.0
		if column.Type != "" {
			typeText = truncateText(column.Type, math.Max(30, node.Width*0.38), 10.5)
			typeWidth = estimateTextWidth(typeText, 10.5)
		}
		columnName := truncateText(
			column.Name,
			math.Max(30, node.Width-44-boolWidth(typeWidth > 0, typeWidth+8)),
			12,
		)
		r.drawText(columnName, node.X+26, rowCenter+4.2, 12, r.theme.Text, "start")
		if typeText != "" {
			r.drawText(typeText, node.X+node.Width-10, rowCenter+3.7, 10.5, r.theme.Subtle, "end")
		}
	}

	if node.HasFooter {
		footerY := node.Y + node.Height - FooterHeight
		r.drawSegment(
			Point{X: node.X, Y: footerY},
			Point{X: node.X + node.Width, Y: footerY},
			1,
			r.theme.Border,
		)
		text := fmt.Sprintf("共 %d 个字段", len(node.Columns))
		if node.Hidden > 0 {
			text = fmt.Sprintf("+%d 个字段", node.Hidden)
		}
		r.drawText(text, node.X+10, footerY+FooterHeight/2+3.5, 10, r.theme.Blue, "start")
	}
}

func mixColor(left, right color.RGBA, ratio float64) color.RGBA {
	channel := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*(1-ratio) + float64(b)*ratio))
	}
	return color.RGBA{
		R: channel(left.R, right.R),
		G: channel(left.G, right.G),
		B: channel(left.B, right.B),
		A: channel(left.A, right.A),
	}
}

func premultiplyColor(value color.RGBA) color.RGBA {
	if value.A == 0 || value.A == 255 {
		return value
	}
	factor := float64(value.A) / 255
	return color.RGBA{
		R: uint8(math.Round(float64(value.R) * factor)),
		G: uint8(math.Round(float64(value.G) * factor)),
		B: uint8(math.Round(float64(value.B) * factor)),
		A: value.A,
	}
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

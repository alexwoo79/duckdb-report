package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/database"
	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// RenderReport renders a Quarto report from the workspace and returns the
// resulting run metadata. Rendering has an eight-minute timeout.
func (a *App) RenderReport(request model.RenderRequest) (model.RenderResult, error) {
	var renderer reportService
	ctx, finish, err := a.beginLongOperation(8*time.Minute, func() error {
		renderer = a.renderer
		return nil
	})
	if err != nil {
		return model.RenderResult{}, err
	}
	defer finish()
	return renderer.Render(ctx, request)
}

type queryExportFormat struct {
	extension   string
	title       string
	displayName string
	write       func(io.Writer, model.QueryResult) error
}

const (
	maxERDiagramExportBytes = 128 << 20
	maxShareQRCodeBytes     = 8 << 20
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

type erDiagramExportFormat struct {
	extension   string
	displayName string
}

// SaveShareQRCode decodes a base64-encoded PNG, prompts for a destination,
// and writes the QR code there. It returns an empty path when the dialog is
// canceled.
func (a *App) SaveShareQRCode(filename, contentBase64 string) (string, error) {
	if a.initErr != nil {
		return "", a.initErr
	}
	defaultFilename := parseShareQRCodeFilename(filename)
	data, err := decodeShareQRCode(contentBase64)
	if err != nil {
		return "", err
	}
	saveFileDialog := a.saveFileDialog
	if saveFileDialog == nil {
		saveFileDialog = runtime.SaveFileDialog
	}
	destination, err := saveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存分享二维码",
		DefaultFilename: defaultFilename,
		Filters: []runtime.FileFilter{
			{DisplayName: "PNG 图片", Pattern: "*.png"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose share QR code destination: %w", err)
	}
	if destination == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(destination), ".png") {
		destination += ".png"
	}
	if err := os.WriteFile(destination, data, 0o644); err != nil {
		return "", fmt.Errorf("write share QR code: %w", err)
	}
	return destination, nil
}

func parseShareQRCodeFilename(raw string) string {
	name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(raw, "\\", "/")))
	name = strings.Map(func(value rune) rune {
		if value < 32 || strings.ContainsRune(`<>:"/\|?*`, value) {
			return '_'
		}
		return value
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "share-分享二维码.png"
	}
	extension := filepath.Ext(name)
	if extension == "" {
		name += ".png"
	} else if !strings.EqualFold(extension, ".png") {
		name = strings.TrimSuffix(name, extension) + ".png"
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if runes := []rune(base); len(runes) > 100 {
		base = string(runes[:100])
	}
	if strings.TrimSpace(base) == "" {
		base = "share-分享二维码"
	}
	return base + ".png"
}

func decodeShareQRCode(contentBase64 string) ([]byte, error) {
	payload := strings.TrimSpace(contentBase64)
	if payload == "" {
		return nil, errors.New("share QR code is empty")
	}
	if int64(len(payload)) > (maxShareQRCodeBytes*4)/3+8 {
		return nil, fmt.Errorf(
			"share QR code exceeds %d bytes",
			maxShareQRCodeBytes,
		)
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("decode share QR code: %w", err)
	}
	if len(data) == 0 {
		return nil, errors.New("share QR code is empty")
	}
	if len(data) > maxShareQRCodeBytes {
		return nil, fmt.Errorf(
			"share QR code exceeds %d bytes",
			maxShareQRCodeBytes,
		)
	}
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, errors.New("share QR code is not a PNG image")
	}
	return data, nil
}

// SaveERDiagram decodes a base64-encoded SVG or PNG diagram, prompts for a
// destination, and writes it to disk. Unsupported extensions and payloads
// larger than 128 MiB are rejected.
func (a *App) SaveERDiagram(filename, contentBase64 string) (string, error) {
	if a.initErr != nil {
		return "", a.initErr
	}
	defaultFilename, format, err := parseERDiagramExportFilename(filename)
	if err != nil {
		return "", err
	}
	data, err := decodeERDiagramExport(contentBase64)
	if err != nil {
		return "", err
	}
	destination, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出 ER 图",
		DefaultFilename: defaultFilename,
		Filters: []runtime.FileFilter{
			{DisplayName: format.displayName, Pattern: "*" + format.extension},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose er diagram destination: %w", err)
	}
	if destination == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(destination), format.extension) {
		destination += format.extension
	}
	if err := os.WriteFile(destination, data, 0o644); err != nil {
		return "", fmt.Errorf("write er diagram export: %w", err)
	}
	return destination, nil
}

func parseERDiagramExportFilename(raw string) (string, erDiagramExportFormat, error) {
	name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(raw, "\\", "/")))
	name = strings.Map(func(value rune) rune {
		if value < 32 || strings.ContainsRune(`<>:"/\|?*`, value) {
			return '_'
		}
		return value
	}, name)
	if name == "" || name == "." {
		name = "er-diagram.svg"
	}
	extension := strings.ToLower(filepath.Ext(name))
	if extension == "" {
		extension = ".svg"
	}
	format := erDiagramExportFormat{extension: extension}
	switch extension {
	case ".svg":
		format.displayName = "SVG 矢量图"
	case ".png":
		format.displayName = "PNG 高清图片"
	default:
		return "", erDiagramExportFormat{}, fmt.Errorf(
			"unsupported er diagram export extension %q",
			extension,
		)
	}
	base := strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	if base == "" {
		base = "er-diagram"
	}
	if runes := []rune(base); len(runes) > 100 {
		base = string(runes[:100])
	}
	return base + extension, format, nil
}

func decodeERDiagramExport(contentBase64 string) ([]byte, error) {
	payload := strings.TrimSpace(contentBase64)
	if payload == "" {
		return nil, errors.New("er diagram export is empty")
	}
	if int64(len(payload)) > (maxERDiagramExportBytes*4)/3+8 {
		return nil, fmt.Errorf(
			"er diagram export exceeds %d bytes",
			maxERDiagramExportBytes,
		)
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("decode er diagram export: %w", err)
	}
	if len(data) == 0 {
		return nil, errors.New("er diagram export is empty")
	}
	if len(data) > maxERDiagramExportBytes {
		return nil, fmt.Errorf(
			"er diagram export exceeds %d bytes",
			maxERDiagramExportBytes,
		)
	}
	return data, nil
}

// ExportQueryCSV prompts for a destination and writes the query result as CSV.
// It returns an empty path when the dialog is canceled or an error when the
// result has no columns.
func (a *App) ExportQueryCSV(result model.QueryResult) (string, error) {
	return a.exportQueryResult(result, queryExportFormat{
		extension:   ".csv",
		title:       "导出查询结果为 CSV",
		displayName: "CSV 文件",
		write:       database.WriteQueryCSV,
	})
}

// ExportQueryParquet prompts for a destination and writes the query result as
// Parquet. It returns an empty path when the dialog is canceled or an error
// when the result has no columns.
func (a *App) ExportQueryParquet(result model.QueryResult) (string, error) {
	return a.exportQueryResult(result, queryExportFormat{
		extension:   ".parquet",
		title:       "导出查询结果为 Parquet",
		displayName: "Parquet 文件",
		write:       database.WriteQueryParquet,
	})
}

func (a *App) exportQueryResult(result model.QueryResult, format queryExportFormat) (string, error) {
	if len(result.Columns) == 0 {
		return "", errors.New("query result has no columns to export")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           format.title,
		DefaultFilename: "query-result-" + time.Now().Format("20060102-150405") + format.extension,
		Filters: []runtime.FileFilter{
			{DisplayName: format.displayName, Pattern: "*" + format.extension},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose %s output: %w", strings.TrimPrefix(format.extension, "."), err)
	}
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), format.extension) {
		path += format.extension
	}
	file, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("create %s output: %w", strings.TrimPrefix(format.extension, "."), err)
	}
	writeErr := format.write(file, result)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return "", fmt.Errorf(
			"write %s output: %w",
			strings.TrimPrefix(format.extension, "."),
			errors.Join(writeErr, closeErr),
		)
	}
	return path, nil
}

// OpenOutput opens a rendered report artifact from a completed run with the
// operating system's default application.
func (a *App) OpenOutput(runID, format string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return a.initErr
	}
	runDir, err := a.store.RunDir(runID)
	if err != nil {
		return err
	}
	output, err := outputPath(runDir, format)
	if err != nil {
		return err
	}
	return openWithSystem(output)
}

// SaveOutput copies a rendered report artifact from a completed run to a
// destination selected by the user and returns the saved path. Canceled
// dialogs return an empty path without error.
func (a *App) SaveOutput(runID, format string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return "", a.initErr
	}
	runDir, err := a.store.RunDir(runID)
	if err != nil {
		return "", err
	}
	source, err := outputPath(runDir, format)
	if err != nil {
		return "", err
	}
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(source), "."))
	destination, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存报告文件",
		DefaultFilename: "duckdb-report-" + runID + "." + extension,
		Filters: []runtime.FileFilter{
			{DisplayName: strings.ToUpper(extension) + " 文件", Pattern: "*." + extension},
		},
	})
	if err != nil {
		return "", fmt.Errorf("choose report destination: %w", err)
	}
	if destination == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(destination), "."+extension) {
		destination += "." + extension
	}
	if err := copyFile(source, destination); err != nil {
		return "", err
	}
	return destination, nil
}

func outputPath(runDir, format string) (string, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format != "html" && format != "pdf" {
		return "", fmt.Errorf("unsupported report format %q", format)
	}
	path := filepath.Join(runDir, "report."+format)
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("report %s output was not found: %w", format, err)
	}
	if info.IsDir() {
		return "", errors.New("report output is a directory")
	}
	return path, nil
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open report output: %w", err)
	}
	defer func() { _ = input.Close() }()
	output, err := os.Create(destination)
	if err != nil {
		return fmt.Errorf("create report destination: %w", err)
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return fmt.Errorf("copy report output: %w", err)
	}
	if err := output.Close(); err != nil {
		return fmt.Errorf("close report destination: %w", err)
	}
	return nil
}

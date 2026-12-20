package dumper

import (
	"archive/zip"
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/klauspost/compress/gzip"
)

const (
	maxInsertRows  = 5000
	maxInsertBytes = 1 << 20 // 1 MiB per extended INSERT
)

type ConnectionSpec struct {
	Host          string
	Port          int
	Database      string
	Username      string
	Password      string
	SkippedTables []string
	StructureOnly []string
}

type DumpOptions struct {
	CompressionMethod string // "gzip" or "none"
	CompressionLevel  int    // 0..9
	TempBaseDir       string
	BackupLogID       string
	DataSourceID      string
}

type Warning struct {
	Message string `json:"message"`
	Object  string `json:"object,omitempty"`
	Error   string `json:"error,omitempty"`
}

type BackupResult struct {
	TempDir            string    `json:"temp_dir"`
	FullPath           string    `json:"full_path"`
	Filename           string    `json:"filename"`
	FileSize           int64     `json:"file_size"`
	TablesBackedUp     int       `json:"tables_backed_up"`
	ViewsBackedUp      int       `json:"views_backed_up"`
	SkippedTables      []string  `json:"skipped_tables"`
	StructureOnlyTable []string  `json:"structure_only_tables"`
	Warnings           []Warning `json:"warnings,omitempty"`
}

func ValidateSpec(spec ConnectionSpec) error {
	if strings.TrimSpace(spec.Host) == "" {
		return errors.New("host cannot be empty")
	}
	if spec.Port < 1 || spec.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if strings.TrimSpace(spec.Database) == "" {
		return errors.New("database name cannot be empty")
	}
	if strings.TrimSpace(spec.Username) == "" {
		return errors.New("username cannot be empty")
	}
	if spec.Password == "" {
		return errors.New("password cannot be empty")
	}
	return nil
}

func buildDSN(spec ConnectionSpec) string {
	cfg := mysql.NewConfig()
	cfg.User = spec.Username
	cfg.Passwd = spec.Password
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", spec.Host, spec.Port)
	cfg.DBName = spec.Database
	cfg.Timeout = 10 * time.Second
	cfg.ReadTimeout = 5 * time.Minute
	cfg.WriteTimeout = 5 * time.Minute
	cfg.ParseTime = false
	cfg.Params = map[string]string{
		"charset": "utf8mb4",
	}
	return cfg.FormatDSN()
}

func Open(ctx context.Context, spec ConnectionSpec) (*sql.DB, error) {
	if err := ValidateSpec(spec); err != nil {
		return nil, err
	}
	conn, err := sql.Open("mysql", buildDSN(spec))
	if err != nil {
		return nil, fmt.Errorf("open mysql connection: %w", err)
	}
	conn.SetMaxOpenConns(2)
	conn.SetMaxIdleConns(1)
	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("connection failed to %s:%d: %w", spec.Host, spec.Port, err)
	}
	return conn, nil
}

func TestConnection(ctx context.Context, spec ConnectionSpec) error {
	conn, err := Open(ctx, spec)
	if err != nil {
		return err
	}
	defer conn.Close()

	var one int
	if err := conn.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("health check query failed: %w", err)
	}
	return nil
}

func Backup(ctx context.Context, spec ConnectionSpec, opts DumpOptions) (*BackupResult, error) {
	conn, err := Open(ctx, spec)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	tempDir := filepath.Join(opts.TempBaseDir, opts.DataSourceID, opts.BackupLogID)
	if err := os.MkdirAll(tempDir, 0o750); err != nil {
		return nil, fmt.Errorf("create temp directory: %w", err)
	}

	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = os.RemoveAll(tempDir)
		}
	}()

	allTables, err := GetTables(ctx, conn, spec.Database)
	if err != nil {
		return nil, err
	}

	tablesToDump := make([]string, 0, len(allTables))
	for _, t := range allTables {
		if !slices.Contains(spec.SkippedTables, t) {
			tablesToDump = append(tablesToDump, t)
		}
	}
	if len(tablesToDump) == 0 {
		return nil, fmt.Errorf("no tables found to backup in database %q", spec.Database)
	}

	method := strings.ToLower(strings.TrimSpace(opts.CompressionMethod))
	if method != "none" {
		method = "gzip"
	}
	level := opts.CompressionLevel
	if level < 0 || level > 9 {
		level = 6
	}

	var dumpedFiles []string
	var warnings []Warning

	for _, table := range tablesToDump {
		structureOnly := slices.Contains(spec.StructureOnly, table)
		ext := "sql.gz"
		if method == "none" {
			ext = "sql"
		}
		outPath := filepath.Join(tempDir, fmt.Sprintf("%s.%s", table, ext))
		if err := DumpTable(ctx, conn, table, structureOnly, outPath, method, level); err != nil {
			return nil, fmt.Errorf("failed to backup table %q: %w", table, err)
		}
		dumpedFiles = append(dumpedFiles, outPath)
	}

	views, err := GetViews(ctx, conn, spec.Database)
	if err != nil {
		warnings = append(warnings, Warning{
			Message: "Failed to list views",
			Error:   err.Error(),
		})
	}
	viewsCount := 0
	for _, view := range views {
		if slices.Contains(spec.SkippedTables, view) {
			continue
		}
		outPath := filepath.Join(tempDir, fmt.Sprintf("view_%s.sql", view))
		if err := DumpView(ctx, conn, view, outPath); err != nil {
			warnings = append(warnings, Warning{
				Message: fmt.Sprintf("Failed to backup view '%s'", view),
				Object:  view,
				Error:   err.Error(),
			})
			continue
		}
		dumpedFiles = append(dumpedFiles, outPath)
		viewsCount++
	}

	ext := "sql.gz"
	if method == "none" {
		ext = "sql"
	}
	structPath := filepath.Join(tempDir, fmt.Sprintf("_database_structure.%s", ext))
	if err := DumpDatabaseStructure(ctx, conn, spec.Database, structPath, method, level); err != nil {
		warnings = append(warnings, Warning{
			Message: "Failed to backup database structure",
			Error:   err.Error(),
		})
		_ = os.Remove(structPath)
	} else if info, statErr := os.Stat(structPath); statErr == nil && info.Size() > 0 {
		dumpedFiles = append(dumpedFiles, structPath)
	}

	zipPath, err := CreateZipArchive(dumpedFiles, tempDir, spec.Database)
	if err != nil {
		return nil, err
	}

	// Remove unzipped intermediate files to keep temp footprint small.
	DeleteUnzippedFiles(tempDir)

	info, err := os.Stat(zipPath)
	if err != nil || info.Size() == 0 {
		return nil, errors.New("ZIP archive was not created or is empty")
	}

	cleanupOnErr = false
	return &BackupResult{
		TempDir:            tempDir,
		FullPath:           zipPath,
		Filename:           filepath.Base(zipPath),
		FileSize:           info.Size(),
		TablesBackedUp:     len(tablesToDump),
		ViewsBackedUp:      viewsCount,
		SkippedTables:      spec.SkippedTables,
		StructureOnlyTable: spec.StructureOnly,
		Warnings:           warnings,
	}, nil
}

func GetTables(ctx context.Context, conn *sql.DB, dbName string) ([]string, error) {
	return querySchemaObjects(ctx, conn, dbName, "BASE TABLE")
}

func GetViews(ctx context.Context, conn *sql.DB, dbName string) ([]string, error) {
	return querySchemaObjects(ctx, conn, dbName, "VIEW")
}

func querySchemaObjects(ctx context.Context, conn *sql.DB, dbName, tableType string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = ? AND table_type = ?
		ORDER BY table_name
	`, dbName, tableType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func openDumpWriter(outPath, method string, level int) (io.Writer, func() error, error) {
	f, err := os.Create(outPath)
	if err != nil {
		return nil, nil, err
	}
	bw := bufio.NewWriterSize(f, 256*1024)
	if method == "gzip" {
		if level < gzip.NoCompression || level > gzip.BestCompression {
			level = gzip.DefaultCompression
		}
		gw, err := gzip.NewWriterLevel(bw, level)
		if err != nil {
			_ = f.Close()
			return nil, nil, err
		}
		return gw, func() error {
			err1 := gw.Close()
			err2 := bw.Flush()
			err3 := f.Close()
			if err1 != nil {
				return err1
			}
			if err2 != nil {
				return err2
			}
			return err3
		}, nil
	}
	return bw, func() error {
		err1 := bw.Flush()
		err2 := f.Close()
		if err1 != nil {
			return err1
		}
		return err2
	}, nil
}

func DumpTable(ctx context.Context, conn *sql.DB, table string, structureOnly bool, outPath, method string, level int) error {
	c, err := conn.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()

	// Use REPEATABLE READ consistent snapshot for point-in-time InnoDB consistency.
	_, _ = c.ExecContext(ctx, "SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ")
	_, _ = c.ExecContext(ctx, "START TRANSACTION WITH CONSISTENT SNAPSHOT")
	defer func() {
		_, _ = c.ExecContext(context.Background(), "ROLLBACK")
	}()

	w, closeFn, err := openDumpWriter(outPath, method, level)
	if err != nil {
		return err
	}

	writeErr := func() error {
		quoted := quoteIdent(table)
		header := fmt.Sprintf(
			"-- Go MySQL Dump\n-- Table: %s\n\nSET NAMES utf8mb4;\nSET FOREIGN_KEY_CHECKS=0;\nSET SQL_MODE='NO_AUTO_VALUE_ON_ZERO';\n\nDROP TABLE IF EXISTS %s;\n",
			table, quoted,
		)
		if _, err := io.WriteString(w, header); err != nil {
			return err
		}

		var tblName, createSQL string
		if err := c.QueryRowContext(ctx, "SHOW CREATE TABLE "+quoted).Scan(&tblName, &createSQL); err != nil {
			return fmt.Errorf("SHOW CREATE TABLE %s: %w", quoted, err)
		}
		if _, err := fmt.Fprintf(w, "%s;\n\n", createSQL); err != nil {
			return err
		}

		if !structureOnly {
			if err := dumpTableData(ctx, c, table, w); err != nil {
				return err
			}
		}

		_, err := io.WriteString(w, "\nSET FOREIGN_KEY_CHECKS=1;\n")
		return err
	}()

	closeErr := closeFn()
	if writeErr != nil {
		_ = os.Remove(outPath)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(outPath)
		return closeErr
	}
	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		return fmt.Errorf("dump file for table %q is empty", table)
	}
	return nil
}

func dumpTableData(ctx context.Context, c *sql.Conn, table string, w io.Writer) error {
	quoted := quoteIdent(table)
	rows, err := c.QueryContext(ctx, "SELECT * FROM "+quoted)
	if err != nil {
		return err
	}
	defer rows.Close()

	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	colCount := len(colTypes)
	if colCount == 0 {
		return nil
	}

	rawVals := make([]sql.RawBytes, colCount)
	scanArgs := make([]any, colCount)
	for i := range rawVals {
		scanArgs[i] = &rawVals[i]
	}

	isNumeric := make([]bool, colCount)
	isBinary := make([]bool, colCount)
	for i, ct := range colTypes {
		dbType := strings.ToUpper(ct.DatabaseTypeName())
		isNumeric[i] = isNumericMySQLType(dbType)
		isBinary[i] = isBinaryMySQLType(dbType)
	}

	insertPrefix := fmt.Sprintf("INSERT INTO %s VALUES ", quoted)

	var buf strings.Builder
	rowsInBatch := 0
	wroteAny := false

	flushBatch := func() error {
		if rowsInBatch == 0 {
			return nil
		}
		buf.WriteString(";\n")
		if _, err := io.WriteString(w, buf.String()); err != nil {
			return err
		}
		buf.Reset()
		rowsInBatch = 0
		return nil
	}

	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := rows.Scan(scanArgs...); err != nil {
			return err
		}
		if !wroteAny {
			if _, err := fmt.Fprintf(w, "LOCK TABLES %s WRITE;\n", quoted); err != nil {
				return err
			}
			wroteAny = true
		}
		if rowsInBatch == 0 {
			buf.WriteString(insertPrefix)
		} else {
			buf.WriteByte(',')
		}
		buf.WriteByte('(')
		for i, raw := range rawVals {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString(FormatSQLLiteral(raw, isNumeric[i], isBinary[i]))
		}
		buf.WriteByte(')')
		rowsInBatch++

		if rowsInBatch >= maxInsertRows || buf.Len() >= maxInsertBytes {
			if err := flushBatch(); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := flushBatch(); err != nil {
		return err
	}
	if wroteAny {
		if _, err := io.WriteString(w, "UNLOCK TABLES;\n"); err != nil {
			return err
		}
	}
	return nil
}

func DumpView(ctx context.Context, conn *sql.DB, view, outPath string) error {
	rows, err := conn.QueryContext(ctx, "SHOW CREATE VIEW "+quoteIdent(view))
	if err != nil {
		return err
	}
	defer rows.Close()

	if !rows.Next() {
		return fmt.Errorf("could not retrieve definition for view %q", view)
	}
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	vals := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return err
	}

	var def string
	for i, col := range cols {
		if strings.EqualFold(col, "Create View") {
			def = string(vals[i])
			break
		}
	}
	if def == "" && len(vals) >= 2 {
		def = string(vals[1])
	}
	if def == "" {
		return fmt.Errorf("empty definition for view %q", view)
	}

	content := fmt.Sprintf("-- View: %s\nDROP VIEW IF EXISTS %s;\n%s;\n", view, quoteIdent(view), def)
	return os.WriteFile(outPath, []byte(content), 0o640)
}

func DumpDatabaseStructure(ctx context.Context, conn *sql.DB, dbName, outPath, method string, level int) error {
	w, closeFn, err := openDumpWriter(outPath, method, level)
	if err != nil {
		return err
	}

	writeErr := func() error {
		header := fmt.Sprintf("-- Database Structure (Routines, Events, Triggers): %s\nSET NAMES utf8mb4;\n\n", dbName)
		if _, err := io.WriteString(w, header); err != nil {
			return err
		}

		if err := dumpRoutines(ctx, conn, dbName, "PROCEDURE", w); err != nil {
			return err
		}
		if err := dumpRoutines(ctx, conn, dbName, "FUNCTION", w); err != nil {
			return err
		}
		if err := dumpEvents(ctx, conn, dbName, w); err != nil {
			return err
		}
		if err := dumpTriggers(ctx, conn, dbName, w); err != nil {
			return err
		}
		return nil
	}()

	closeErr := closeFn()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func dumpRoutines(ctx context.Context, conn *sql.DB, dbName, kind string, w io.Writer) error {
	rows, err := conn.QueryContext(ctx, fmt.Sprintf("SHOW %s STATUS WHERE Db = ?", kind), dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	nameIdx := indexOfFold(cols, "Name")
	if nameIdx < 0 {
		return nil
	}
	var names []string
	for rows.Next() {
		vals := make([]sql.RawBytes, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		names = append(names, string(vals[nameIdx]))
	}
	for _, name := range names {
		def, err := showCreateColumn(ctx, conn, fmt.Sprintf("SHOW CREATE %s %s", kind, quoteIdent(name)), "Create "+titleCase(kind))
		if err != nil || def == "" {
			continue
		}
		_, err = fmt.Fprintf(w, "DROP %s IF EXISTS %s;\nDELIMITER ;;\n%s ;;\nDELIMITER ;\n\n", kind, quoteIdent(name), def)
		if err != nil {
			return err
		}
	}
	return nil
}

func dumpEvents(ctx context.Context, conn *sql.DB, dbName string, w io.Writer) error {
	rows, err := conn.QueryContext(ctx, "SHOW EVENTS FROM "+quoteIdent(dbName))
	if err != nil {
		return err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	nameIdx := indexOfFold(cols, "Name")
	if nameIdx < 0 {
		return nil
	}
	var names []string
	for rows.Next() {
		vals := make([]sql.RawBytes, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		names = append(names, string(vals[nameIdx]))
	}
	for _, name := range names {
		def, err := showCreateColumn(ctx, conn, "SHOW CREATE EVENT "+quoteIdent(name), "Create Event")
		if err != nil || def == "" {
			continue
		}
		_, err = fmt.Fprintf(w, "DROP EVENT IF EXISTS %s;\nDELIMITER ;;\n%s ;;\nDELIMITER ;\n\n", quoteIdent(name), def)
		if err != nil {
			return err
		}
	}
	return nil
}

func dumpTriggers(ctx context.Context, conn *sql.DB, dbName string, w io.Writer) error {
	rows, err := conn.QueryContext(ctx, "SHOW TRIGGERS FROM "+quoteIdent(dbName))
	if err != nil {
		return err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	nameIdx := indexOfFold(cols, "Trigger")
	if nameIdx < 0 {
		return nil
	}
	var names []string
	for rows.Next() {
		vals := make([]sql.RawBytes, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		names = append(names, string(vals[nameIdx]))
	}
	for _, name := range names {
		def, err := showCreateColumn(ctx, conn, "SHOW CREATE TRIGGER "+quoteIdent(name), "SQL Original Statement")
		if err != nil || def == "" {
			continue
		}
		_, err = fmt.Fprintf(w, "DROP TRIGGER IF EXISTS %s;\nDELIMITER ;;\n%s ;;\nDELIMITER ;\n\n", quoteIdent(name), def)
		if err != nil {
			return err
		}
	}
	return nil
}

func showCreateColumn(ctx context.Context, conn *sql.DB, query, colName string) (string, error) {
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		return "", nil
	}
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	idx := indexOfFold(cols, colName)
	if idx < 0 {
		return "", nil
	}
	vals := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return "", err
	}
	return string(vals[idx]), nil
}

func CreateZipArchive(files []string, tempDir, databaseName string) (string, error) {
	zipName := fmt.Sprintf("%s_%s.zip", databaseName, time.Now().UTC().Format("20060102150405"))
	zipPath := filepath.Join(tempDir, zipName)

	zf, err := os.Create(zipPath)
	if err != nil {
		return "", fmt.Errorf("create zip file: %w", err)
	}
	zw := zip.NewWriter(zf)

	hasCompressed := false
	names := make([]string, 0, len(files))

	for _, fp := range files {
		base := filepath.Base(fp)
		names = append(names, base)
		isCompressed := strings.HasSuffix(base, ".gz") || strings.HasSuffix(base, ".bz2") || strings.HasSuffix(base, ".zst") || strings.HasSuffix(base, ".lz4")
		if isCompressed {
			hasCompressed = true
		}

		method := zip.Deflate
		if isCompressed {
			method = zip.Store
		}
		header := &zip.FileHeader{
			Name:     base,
			Method:   method,
			Modified: time.Now().UTC(),
		}
		entry, err := zw.CreateHeader(header)
		if err != nil {
			_ = zw.Close()
			_ = zf.Close()
			return "", err
		}
		src, err := os.Open(fp)
		if err != nil {
			_ = zw.Close()
			_ = zf.Close()
			return "", err
		}
		_, copyErr := io.Copy(entry, src)
		_ = src.Close()
		if copyErr != nil {
			_ = zw.Close()
			_ = zf.Close()
			return "", copyErr
		}
	}

	tableCount := len(files)
	if tableCount > 0 {
		tableCount--
	}
	meta := map[string]any{
		"database":    databaseName,
		"backup_date": time.Now().UTC().Format(time.RFC3339),
		"table_count": tableCount,
		"files":       names,
		"version":     "1.0",
	}
	metaBytes, err := json.MarshalIndent(meta, "", "    ")
	if err != nil {
		_ = zw.Close()
		_ = zf.Close()
		return "", err
	}
	mw, err := zw.Create("backup_metadata.json")
	if err != nil {
		_ = zw.Close()
		_ = zf.Close()
		return "", err
	}
	if _, err := mw.Write(metaBytes); err != nil {
		_ = zw.Close()
		_ = zf.Close()
		return "", err
	}

	if hasCompressed {
		ew, err := zw.Create("extractor.sh")
		if err != nil {
			_ = zw.Close()
			_ = zf.Close()
			return "", err
		}
		if _, err := io.WriteString(ew, extractorScript); err != nil {
			_ = zw.Close()
			_ = zf.Close()
			return "", err
		}
	}

	if err := zw.Close(); err != nil {
		_ = zf.Close()
		return "", err
	}
	if err := zf.Close(); err != nil {
		return "", err
	}
	return zipPath, nil
}

func DeleteUnzippedFiles(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".zip") {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func FormatSQLLiteral(raw sql.RawBytes, isNumeric, isBinary bool) string {
	if raw == nil {
		return "NULL"
	}
	if isBinary {
		if len(raw) == 0 {
			return "''"
		}
		return "0x" + hex.EncodeToString(raw)
	}
	if isNumeric && len(raw) > 0 {
		return string(raw)
	}
	var b strings.Builder
	b.Grow(len(raw) + 2)
	b.WriteByte('\'')
	for _, ch := range raw {
		switch ch {
		case 0:
			b.WriteString(`\0`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\\':
			b.WriteString(`\\`)
		case '\'':
			b.WriteString(`\'`)
		case '"':
			b.WriteString(`\"`)
		case 0x1a:
			b.WriteString(`\Z`)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func quoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func isNumericMySQLType(t string) bool {
	t = strings.TrimPrefix(t, "UNSIGNED ")
	switch t {
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "INTEGER", "BIGINT", "DECIMAL", "NUMERIC", "FLOAT", "DOUBLE", "REAL", "YEAR":
		return true
	default:
		return strings.Contains(t, "INT") || strings.Contains(t, "DECIMAL") || strings.Contains(t, "FLOAT") || strings.Contains(t, "DOUBLE")
	}
}

func isBinaryMySQLType(t string) bool {
	switch t {
	case "BINARY", "VARBINARY", "TINYBLOB", "BLOB", "MEDIUMBLOB", "LONGBLOB", "BIT", "GEOMETRY", "POINT", "LINESTRING", "POLYGON":
		return true
	default:
		return strings.Contains(t, "BLOB") || strings.Contains(t, "BINARY")
	}
}

func indexOfFold(slice []string, target string) int {
	for i, s := range slice {
		if strings.EqualFold(s, target) {
			return i
		}
	}
	return -1
}

func titleCase(s string) string {
	s = strings.ToLower(s)
	if len(s) == 0 {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

const extractorScript = `#!/bin/bash

# MySQL Backup Extractor Script
# This script extracts compressed .gz files to readable .sql files

echo "MySQL Backup Extractor"
echo "======================="
echo

if ! command -v gzip &> /dev/null; then
    echo "Error: gzip command not found. Please install gzip to extract compressed files."
    exit 1
fi

extract_file() {
    local gz_file="$1"
    local sql_file="${gz_file%.gz}"

    if [[ -f "$gz_file" ]]; then
        echo "Extracting: $gz_file -> $sql_file"
        if gunzip -c "$gz_file" > "$sql_file" 2>/dev/null; then
            echo "✓ Successfully extracted: $sql_file"
        else
            echo "✗ Failed to extract: $gz_file"
            return 1
        fi
    else
        echo "✗ File not found: $gz_file"
        return 1
    fi
}

extracted_count=0
failed_count=0

echo "Scanning for .gz files..."
echo

for gz_file in *.gz; do
    if [[ -f "$gz_file" ]]; then
        if extract_file "$gz_file"; then
            ((extracted_count++))
        else
            ((failed_count++))
        fi
        echo
    fi
done

echo "Extraction Summary:"
echo "=================="
echo "Successfully extracted: $extracted_count files"
echo "Failed extractions: $failed_count files"
echo

if [[ $extracted_count -gt 0 ]]; then
    echo "✓ Extraction completed!"
    echo
    echo "Available SQL files:"
    ls -la *.sql 2>/dev/null || echo "No SQL files found."
else
    echo "No .gz files were found to extract."
fi
`

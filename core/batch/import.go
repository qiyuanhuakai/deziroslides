package batch

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// ReadRecords imports a bounded, UTF-8 table, using the destination schema
// rather than guessing types from the first row. Empty CSV fields and null
// cells denote absence. Missing required fields therefore fail validation.
// No file names, filesystem or script access are involved.
func ReadRecords(ctx context.Context, r io.Reader, format string, spec contract.Schema) ([]any, error) {
	const maxBytes = 6 << 20
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := spec.Check(); err != nil {
		return nil, err
	}
	if spec.Type != "array" || spec.Items == nil || spec.Items.Type != "object" {
		return nil, contract.Error("invalid_schema", "table", "expected an array of records")
	}
	if r == nil {
		return nil, contract.Error("invalid_input", "table", "missing stream")
	}
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBytes {
		return nil, contract.Error("budget_exceeded", "table", "table exceeds input budget")
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(b) {
		return nil, contract.Error("invalid_input", "table", "expected UTF-8")
	}
	limit := 250000
	if spec.MaxItems != nil {
		limit = min(limit, *spec.MaxItems)
	}
	rows := []any{}
	budget := 500000
	push := func(row contract.Object, line int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		budget -= 1 + len(row)
		if len(rows) >= limit || budget < 0 {
			return contract.Error("budget_exceeded", "table", "too many rows or cells")
		}
		for k, v := range row {
			if v == nil {
				if _, ok := spec.Items.Properties[k]; ok {
					delete(row, k)
				}
			}
		}
		if err := spec.Items.ValidateAt(fmt.Sprintf("table.line[%d]", line), row); err != nil {
			return err
		}
		rows = append(rows, row)
		return nil
	}
	switch strings.ToLower(strings.TrimPrefix(format, ".")) {
	case "jsonl", "ndjson":
		n := 0
		for line := range bytes.Lines(b) {
			n++
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var row contract.Object
			if err := contract.Decode(line, &row, maxBytes); err != nil {
				return nil, contract.Error("invalid_input", fmt.Sprintf("table.line[%d]", n), err.Error())
			}
			if err := push(row, n); err != nil {
				return nil, err
			}
		}
	case "csv", "tsv":
		rd := csv.NewReader(bytes.NewReader(b))
		if strings.EqualFold(strings.TrimPrefix(format, "."), "tsv") {
			rd.Comma = '\t'
		}
		// csv.Reader grows a field-index vector before checking the column
		// count. Bound even malformed, separator-only records before allocation.
		if !boundedColumns(b, byte(rd.Comma)) {
			return nil, contract.Error("budget_exceeded", "table", "too many columns")
		}
		rd.ReuseRecord = true
		names, err := rd.Read()
		if err != nil {
			return nil, contract.Error("invalid_input", "table", "expected a header row")
		}
		names = append([]string(nil), names...)
		seen := map[string]bool{}
		types := make([]string, len(names))
		for j, k := range names {
			field, ok := spec.Items.Properties[k]
			if !ok || seen[k] || field.Type == "array" || field.Type == "object" {
				return nil, contract.Error("invalid_input", fmt.Sprintf("table.header[%d]", j+1), "unknown, repeated or non-scalar field")
			}
			seen[k] = true
			types[j] = field.Type
		}
		for {
			record, err := rd.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, contract.Error("invalid_input", "table", err.Error())
			}
			line, _ := rd.FieldPos(0)
			item := make(contract.Object, len(names))
			for j, v := range record {
				if v == "" {
					continue
				}
				bad := func() error {
					return contract.Error("invalid_input", fmt.Sprintf("table.line[%d].%s", line, names[j]), "expected "+types[j])
				}
				var value any = v
				switch types[j] {
				case "number", "integer":
					n, err := strconv.ParseFloat(v, 64)
					if err != nil || !json.Valid([]byte(v)) {
						return nil, bad()
					}
					value = n
				case "boolean":
					if v != "true" && v != "false" {
						return nil, bad()
					}
					value = v == "true"
				}
				item[names[j]] = value
			}
			if err := push(item, line); err != nil {
				return nil, err
			}
		}
	default:
		return nil, contract.Error("invalid_input", "table", "expected CSV, TSV or JSONL")
	}
	if err := spec.ValidateAt("table", rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func boundedColumns(b []byte, separator byte) bool {
	count := 1
	quoted := false
	for _, c := range b {
		switch c {
		case '"':
			quoted = !quoted
		case separator:
			if !quoted {
				count++
				if count > 4096 {
					return false
				}
			}
		case '\n':
			if !quoted {
				count = 1
			}
		}
	}
	return true
}

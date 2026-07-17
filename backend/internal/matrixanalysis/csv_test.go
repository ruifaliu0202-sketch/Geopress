package matrixanalysis

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestExportCSVUsesUTF8AndNeutralizesSpreadsheetFormulas(t *testing.T) {
	result := Result{ByAccount: []Aggregate{{Key: "+account", Label: "  =SUM(A1:A2)", Confidence: "low", ComparisonReasons: []string{"@reason"}}}}
	raw, err := ExportCSV(result, "account")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("CSV is missing UTF-8 BOM")
	}
	rows, err := csv.NewReader(strings.NewReader(string(raw[3:]))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	header := map[string]int{}
	for index, value := range rows[0] {
		header[value] = index
	}
	if rows[1][1] != "'+account" || rows[1][2] != "'  =SUM(A1:A2)" || rows[1][header["comparison_reasons"]] != "'@reason" {
		t.Fatalf("unsafe CSV row: %#v", rows[1])
	}
	joined := string(raw)
	for _, forbidden := range []string{"credential", "session", "raw_headers", "evidenceIds"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("CSV contains %q", forbidden)
		}
	}
}

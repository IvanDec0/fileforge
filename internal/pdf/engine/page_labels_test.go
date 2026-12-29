package engine

import (
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

func pageLabelsTestBlankPDF(t *testing.T, pages int) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pages.pdf")
	testutil.WriteBlankPDF(t, path, pages)
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture PDF: %v", err)
	}

	return payload
}

func TestVerifyPageLabelsDataRejectsMismatchedLabels(t *testing.T) {
	payload := pageLabelsTestBlankPDF(t, 3)
	plan := PageLabelsPlan{
		Mode: PageLabelsModeSet,
		Ranges: []PageLabelsRange{
			{StartPage: 1, Style: "D", Prefix: "p-", StartNumber: 1},
		},
	}
	verifyErr := verifyPageLabelsData(payload, plan, 3)
	if verifyErr == nil || verifyErr.Code != ErrorCodePageLabelsVerifyFailed {
		t.Fatalf("verify unlabeled PDF = %+v, want %s", verifyErr, ErrorCodePageLabelsVerifyFailed)
	}

	pageCountErr := verifyPageLabelsData(payload, PageLabelsPlan{Mode: PageLabelsModeClear, Ranges: []PageLabelsRange{}}, 4)
	if pageCountErr == nil || pageCountErr.Code != ErrorCodePageLabelsVerifyFailed {
		t.Fatalf("verify wrong page count = %+v, want %s", pageCountErr, ErrorCodePageLabelsVerifyFailed)
	}
}

func TestVerifyPageLabelsDataAcceptsNormalizedLabels(t *testing.T) {
	input := filepath.Join(t.TempDir(), "labeled.pdf")
	testutil.WriteBlankPDF(t, input, 2)
	doc, err := pdfedit.OpenFile(input)
	if err != nil {
		t.Fatalf("open labeled fixture: %v", err)
	}
	if err := doc.SetPageLabels([]pdfedit.PageLabelRange{
		{StartPage: 0, Style: pdfedit.PageLabelStyleRomanLower, StartNumber: 1},
		{StartPage: 1, Style: pdfedit.PageLabelStyleDecimal, Prefix: "p-", StartNumber: 4},
	}); err != nil {
		t.Fatalf("set fixture labels: %v", err)
	}
	payload, err := doc.Bytes(pdfedit.SaveOptions{})
	if err != nil {
		t.Fatalf("serialize fixture: %v", err)
	}

	plan := PageLabelsPlan{
		Mode: PageLabelsModeSet,
		Ranges: []PageLabelsRange{
			{StartPage: 1, Style: "r", Prefix: "", StartNumber: 1},
			{StartPage: 2, Style: "D", Prefix: "p-", StartNumber: 4},
		},
	}
	if verifyErr := verifyPageLabelsData(payload, plan, 2); verifyErr != nil {
		t.Fatalf("verify matching labels: %+v", verifyErr)
	}

	clearPlan := PageLabelsPlan{Mode: PageLabelsModeClear, Ranges: []PageLabelsRange{}}
	if verifyErr := verifyPageLabelsData(payload, clearPlan, 2); verifyErr == nil || verifyErr.Code != ErrorCodePageLabelsVerifyFailed {
		t.Fatalf("verify clear against labeled PDF = %+v, want %s", verifyErr, ErrorCodePageLabelsVerifyFailed)
	}
}

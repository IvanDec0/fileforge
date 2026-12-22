package recipes

import "github.com/IvanDec0/go-pdfgen/pdfedit"

func pdfeditPageCount(path string) (int, error) {
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		return 0, err
	}
	return doc.PageCount(), nil
}

package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const startTimeout = 30 * time.Second

type Reader struct {
	pool     pdfium.Pool
	instance pdfium.Pdfium
}

func NewReader() (*Reader, error) {
	pool, err := webassembly.Init(webassembly.Config{MinIdle: 1, MaxIdle: 1, MaxTotal: 1})
	if err != nil {
		return nil, fmt.Errorf("start PDF reader: %w", err)
	}
	instance, err := pool.GetInstance(startTimeout)
	if err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("start PDF reader: %w", err)
	}
	return &Reader{pool: pool, instance: instance}, nil
}

func (r *Reader) Close() {
	_ = r.instance.Close()
	_ = r.pool.Close()
}

func (r *Reader) Text(data []byte) (string, error) {
	doc, err := r.instance.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return "", fmt.Errorf("open PDF: %w", err)
	}
	defer func() {
		_, _ = r.instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}()
	count, err := r.instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return "", fmt.Errorf("count pages: %w", err)
	}

	var text strings.Builder
	for i := range count.PageCount {
		page, err := r.instance.GetPageText(&requests.GetPageText{
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}},
		})
		if err != nil {
			return "", fmt.Errorf("read page %d: %w", i+1, err)
		}
		text.WriteString(page.Text + "\n")
	}
	return text.String(), nil
}

func ReadDir(dir string) ([]domain.File, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.pdf"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no PDF files in %s", dir)
	}
	files := make([]domain.File, len(paths))
	for i, path := range paths {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, err
		}
		files[i] = domain.File{Name: filepath.Base(path), Data: data}
	}
	return files, nil
}

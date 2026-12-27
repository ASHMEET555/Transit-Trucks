package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/ledongthuc/pdf"
)

const (
	maxDocumentBytes = 10 * 1024 * 1024
	maxDocumentPages = 20
)

type extractedField struct {
	Value   string `json:"value"`
	Page    int    `json:"page,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

type extractedFields map[string]extractedField

func extractDocumentText(ctx context.Context, path, contentType string) (pages []string, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch contentType {
	case "application/pdf":
		return extractPDFPages(ctx, path)
	case "image/jpeg", "image/png":
		text, ocrErr := ocrFile(ctx, path)
		if ocrErr != nil {
			return nil, ocrErr
		}
		return []string{text}, nil
	default:
		return nil, fmt.Errorf("unsupported content type")
	}
}

func extractPDFPages(ctx context.Context, path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	reader, err := pdf.NewReader(f, st.Size())
	if err != nil {
		return nil, fmt.Errorf("pdf parse failed: %w", err)
	}
	if reader.NumPage() > maxDocumentPages {
		return nil, fmt.Errorf("pdf exceeds %d page limit", maxDocumentPages)
	}
	pages := make([]string, 0, reader.NumPage())
	empty := true
	for i := 1; i <= reader.NumPage(); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page := reader.Page(i)
		text, pageErr := page.GetPlainText(nil)
		if pageErr != nil {
			return nil, fmt.Errorf("pdf page %d: %w", i, pageErr)
		}
		text = strings.TrimSpace(text)
		if text != "" {
			empty = false
		}
		pages = append(pages, text)
	}
	if empty {
		ocrPages, ocrErr := ocrPDFPages(ctx, path, reader.NumPage())
		if ocrErr != nil {
			return nil, ocrErr
		}
		return ocrPages, nil
	}
	return pages, nil
}

func ocrPDFPages(ctx context.Context, pdfPath string, pageCount int) ([]string, error) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return nil, fmt.Errorf("image-only pdf requires pdftoppm and tesseract for OCR")
	}
	tmp, err := os.MkdirTemp("", "transitops-ocr-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	prefix := filepath.Join(tmp, "page")
	cmd := exec.CommandContext(ctx, "pdftoppm", "-png", "-r", "200", pdfPath, prefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("document extraction timed out")
		}
		return nil, fmt.Errorf("pdftoppm failed: %s", strings.TrimSpace(string(out)))
	}
	pages := make([]string, 0, pageCount)
	for i := 1; i <= pageCount; i++ {
		img := fmt.Sprintf("%s-%d.png", prefix, i)
		if _, err := os.Stat(img); err != nil {
			img = fmt.Sprintf("%s-%02d.png", prefix, i)
		}
		text, ocrErr := ocrFile(ctx, img)
		if ocrErr != nil {
			return nil, ocrErr
		}
		pages = append(pages, text)
	}
	return pages, nil
}

func ocrFile(ctx context.Context, path string) (string, error) {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return "", fmt.Errorf("OCR adapter unavailable: install tesseract")
	}
	cmd := exec.CommandContext(ctx, bin, path, "stdout", "--psm", "6")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("document extraction timed out")
		}
		return "", fmt.Errorf("tesseract failed: %s", strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func normalizePageText(page string) string {
	labels := []string{
		"Load Number", "Load #", "Bill To", "Bill-To", "Pickup Address", "Pickup",
		"Destination", "Drop-off Address", "Rate:", "Amount:", "Signed:",
	}
	out := page
	for _, label := range labels {
		out = strings.ReplaceAll(out, label, "\n"+label)
	}
	return strings.TrimSpace(out)
}

func parseExtractedFields(docType string, pages []string) extractedFields {
	normalized := make([]string, len(pages))
	for i, page := range pages {
		normalized[i] = normalizePageText(page)
	}
	pages = normalized
	fields := extractedFields{}
	switch docType {
	case "rate_confirmation":
		fields["external_ref"] = findLabeled(pages, []string{"load number", "load #", "load no", "reference", "ref #", "pro number", "order number"})
		fields["bill_to"] = findLabeled(pages, []string{"bill to", "bill-to", "customer", "broker"})
		fields["pickup_address"] = findLabeled(pages, []string{"pickup address", "shipper address", "origin", "pickup"})
		fields["dropoff_address"] = findLabeled(pages, []string{"drop-off address", "dropoff address", "consignee address", "destination", "delivery"})
		fields["pickup_at"] = findLabeled(pages, []string{"pickup date", "pickup appointment", "ship date"})
		fields["dropoff_at"] = findLabeled(pages, []string{"delivery date", "drop-off date", "dropoff date", "delivery appointment"})
		fields["amount"] = findAmount(pages)
		fields["currency"] = findCurrency(pages)
	case "bol", "pod":
		fields["external_ref"] = findLabeled(pages, []string{"load number", "load #", "reference", "bol number", "pro number"})
		fields["signed"] = findSigned(pages)
	}
	return fields
}

func findLabeled(pages []string, labels []string) extractedField {
	for i, page := range pages {
		lines := strings.Split(page, "\n")
		for _, line := range lines {
			lower := strings.ToLower(line)
			for _, label := range labels {
				if idx := strings.Index(lower, label); idx >= 0 {
					value := strings.TrimSpace(line[idx+len(label):])
					value = strings.TrimLeft(value, ":-# ")
					if value == "" {
						continue
					}
					return extractedField{Value: clip(value, 240), Page: i + 1, Snippet: clip(strings.TrimSpace(line), 240)}
				}
			}
		}
	}
	return extractedField{}
}

func findAmount(pages []string) extractedField {
	re := regexp.MustCompile(`(?i)(?:rate|amount|total|pay|linehaul)[^\d$]{0,12}\$?\s*([0-9]{1,3}(?:,[0-9]{3})*(?:\.[0-9]{2})|[0-9]+\.[0-9]{2}|[0-9]+)`)
	for i, page := range pages {
		if m := re.FindStringSubmatch(page); len(m) == 2 {
			return extractedField{Value: strings.ReplaceAll(m[1], ",", ""), Page: i + 1, Snippet: clip(m[0], 240)}
		}
	}
	return extractedField{}
}

func findCurrency(pages []string) extractedField {
	joined := strings.ToUpper(strings.Join(pages, "\n"))
	switch {
	case strings.Contains(joined, "USD") || strings.Contains(joined, "$"):
		return extractedField{Value: "USD"}
	case strings.Contains(joined, "INR") || strings.Contains(joined, "RS"):
		return extractedField{Value: "INR"}
	case strings.Contains(joined, "EUR"):
		return extractedField{Value: "EUR"}
	default:
		return extractedField{Value: "USD"}
	}
}

func findSigned(pages []string) extractedField {
	joined := strings.ToLower(strings.Join(pages, "\n"))
	if strings.Contains(joined, "unsigned") || strings.Contains(joined, "signature missing") {
		return extractedField{Value: "no", Snippet: "unsigned"}
	}
	if strings.Contains(joined, "signed") || strings.Contains(joined, "signature") {
		return extractedField{Value: "yes", Snippet: "signature"}
	}
	return extractedField{}
}

func clip(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func sniffContentType(header string, data []byte) (string, error) {
	if len(data) >= 4 && bytes.Equal(data[:4], []byte("%PDF")) {
		return "application/pdf", nil
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg", nil
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "image/png", nil
	}
	_ = header
	return "", fmt.Errorf("file must be PDF, JPEG, or PNG")
}

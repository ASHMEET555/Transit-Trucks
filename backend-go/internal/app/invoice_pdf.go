package app

import (
	"bytes"
	"fmt"
	"strings"
)

func buildInvoicePDF(number, billTo, terms, currency string, totalMinor int64, lines []invoiceLine, docs []string) []byte {
	var body strings.Builder
	body.WriteString("TransitOps Invoice\n")
	body.WriteString("Number: " + number + "\n")
	body.WriteString("Bill to: " + billTo + "\n")
	body.WriteString("Terms: " + terms + "\n")
	for _, line := range lines {
		body.WriteString(fmt.Sprintf("%s  %s %.2f\n", line.Description, currency, float64(line.AmountMinor)/100))
	}
	body.WriteString(fmt.Sprintf("Total: %s %.2f\n", currency, float64(totalMinor)/100))
	if len(docs) > 0 {
		body.WriteString("Delivery packet: " + strings.Join(docs, ", ") + "\n")
	}
	return simpleTextPDF(body.String())
}

func simpleTextPDF(text string) []byte {
	escaped := strings.ReplaceAll(text, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "(", "\\(")
	escaped = strings.ReplaceAll(escaped, ")", "\\)")
	escaped = strings.ReplaceAll(escaped, "\n", ") Tj T* (")
	content := "BT /F1 11 Tf 50 740 Td (" + escaped + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer << /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

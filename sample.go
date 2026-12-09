package main

// sample.go — a small, real PDF to try the prototype with.
// It builds a minimal but valid PDF file (one page, plain text),
// computing the cross-reference table itself so the offsets are
// always right. This is a SAMPLE document only — not a real
// customer's document.

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

// sampleLines is the text on the sample page.
var sampleLines = []struct {
	size int
	y    int
	text string
}{
	{18, 740, "CBE FIRMA - SAMPLE LOAN AGREEMENT"},
	{12, 700, "Borrower: Abebe Tesfaye"},
	{12, 680, "Lender: Commercial Bank of Ethiopia"},
	{12, 660, "Amount: 500,000 ETB"},
	{12, 640, "Purpose: Small business loan"},
	{12, 600, "This is a sample document for the CBE Firma prototype."},
	{12, 580, "It is not a real customer's document."},
}

// pdfEscape escapes the two characters that are special in a PDF string.
func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	return s
}

// WriteSamplePDF writes a one-page PDF to the given path.
func WriteSamplePDF(path string) error {
	var stream bytes.Buffer
	for _, l := range sampleLines {
		fmt.Fprintf(&stream, "BT /F1 %d Tf 72 %d Td (%s) Tj ET\n", l.size, l.y, pdfEscape(l.text))
	}

	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, o := range objects {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	offsets = append(offsets, buf.Len())
	fmt.Fprintf(&buf, "5 0 obj\n<< /Length %d >>\nstream\n", stream.Len())
	buf.Write(stream.Bytes())
	buf.WriteString("endstream\nendobj\n")

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 6\n")
	buf.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefPos)
	return os.WriteFile(path, buf.Bytes(), 0644)
}

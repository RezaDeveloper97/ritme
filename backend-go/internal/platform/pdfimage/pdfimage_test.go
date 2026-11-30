package pdfimage

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blankPDF is a minimal PDF with n empty A4 pages.
func blankPDF(n int) []byte {
	var b bytes.Buffer
	var offs []int
	obj := func(body string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), body)
	}
	b.WriteString("%PDF-1.4\n")
	kids := ""
	for i := range n {
		kids += fmt.Sprintf("%d 0 R ", 3+i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, n))
	for range n {
		obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return b.Bytes()
}

func TestPages(t *testing.T) {
	if !Available() {
		t.Skip("poppler (pdftoppm, pdfinfo) is not installed")
	}
	ctx := context.Background()

	pages, err := Pages(ctx, blankPDF(3), 10)
	require.NoError(t, err)
	require.Len(t, pages, 3)
	for _, p := range pages {
		assert.Equal(t, []byte{0xFF, 0xD8, 0xFF}, p[:3], "a JPEG")
	}

	pages, err = Pages(ctx, blankPDF(3), 2)
	require.NoError(t, err)
	assert.Len(t, pages, 2, "the page cap")

	for name, data := range map[string][]byte{"empty": nil, "not a pdf": []byte("%PDF-1.4 nothing"), "html": []byte("<html></html>")} {
		_, err = Pages(ctx, data, 10)
		require.ErrorIs(t, err, ErrUnreadable, name)
	}

	gone, cancel := context.WithCancel(ctx)
	cancel()
	_, err = Pages(gone, blankPDF(1), 10)
	require.Error(t, err)

	Wipe(pages)
	assert.Nil(t, pages[0])
}

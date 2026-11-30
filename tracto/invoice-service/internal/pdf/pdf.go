// Package pdf checks and merges PDF files with pdfcpu.
package pdf

import (
	"context"
	"fmt"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// Info is what a check reads from a PDF file.
type Info struct {
	Pages   int
	Size    int64
	Subject string
	Title   string
}

func conf() *model.Configuration {
	c := model.NewDefaultConfiguration()
	c.ValidationMode = model.ValidationRelaxed
	return c
}

// Check validates a PDF file and reads its page count, size, Subject and Title. An empty file,
// a file that is not a PDF and a PDF without pages are errors.
func Check(path string) (Info, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Info{}, err
	}
	if st.Size() == 0 {
		return Info{Size: 0}, fmt.Errorf("the file is empty")
	}
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	ctx := context.Background()
	if err := api.Validate(ctx, f, conf(), nil); err != nil {
		return Info{Size: st.Size()}, fmt.Errorf("not a readable PDF: %v", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return Info{}, err
	}
	pi, err := api.PDFInfo(ctx, f, st.Name(), nil, false, conf())
	if err != nil {
		return Info{Size: st.Size()}, fmt.Errorf("not a readable PDF: %v", err)
	}
	info := Info{Pages: pi.PageCount, Size: st.Size(), Subject: pi.Subject, Title: pi.Title}
	if info.Pages < 1 {
		return info, fmt.Errorf("the PDF has no pages")
	}
	return info, nil
}

// Merge joins the files, in order, into out (replacing it).
func Merge(files []string, out string) error {
	if len(files) == 0 {
		return fmt.Errorf("nothing to merge")
	}
	_ = os.Remove(out)
	return api.MergeCreateFile(context.Background(), files, out, false, conf())
}

// SetInfo writes the Title and Subject of a PDF file in place.
func SetInfo(path, title, subject string) error {
	return api.AddPropertiesFile(context.Background(), path, "", map[string]string{"Title": title, "Subject": subject}, conf())
}

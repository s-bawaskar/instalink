package convert

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"sort"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/yuin/goldmark"
)

func init() { api.DisableConfigDir() }

// imageToPDF wraps one image in a PDF page (HEIC/GIF/etc. go through JPEG first).
func imageToPDF(in, stem, outDir string) (string, error) {
	src := in
	if !InList(ExtOf(in), "jpg", "jpeg", "png") {
		tmp, err := imageTool("img-jpg", in, stem+"-tmp", "", os.TempDir())
		if err != nil {
			return "", err
		}
		defer os.Remove(tmp)
		src = tmp
	}
	out := UniquePath(outDir, stem+".pdf")
	if err := api.ImportImagesFile(context.Background(), []string{src}, out, nil, nil); err != nil {
		os.Remove(out)
		return "", err
	}
	return out, nil
}

// textConvert handles md→html, csv→json and json→csv.
func textConvert(in, stem, target, outDir string) (string, error) {
	raw, err := os.ReadFile(in)
	if err != nil {
		return "", err
	}
	var data []byte
	switch {
	case target == "html":
		var b bytes.Buffer
		b.WriteString("<!doctype html><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><body style=\"font:16px/1.5 system-ui;max-width:720px;margin:2em auto;padding:0 1em\">")
		if err := goldmark.Convert(raw, &b); err != nil {
			return "", err
		}
		data = b.Bytes()
	case target == "json":
		rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))).ReadAll()
		if err != nil || len(rows) == 0 {
			return "", errors.New("can't read CSV")
		}
		objs := make([]map[string]string, 0, len(rows)-1)
		for _, r := range rows[1:] {
			o := map[string]string{}
			for i, h := range rows[0] {
				if i < len(r) {
					o[h] = r[i]
				}
			}
			objs = append(objs, o)
		}
		data, _ = json.MarshalIndent(objs, "", "  ")
	case target == "csv":
		var objs []map[string]any
		if json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &objs) != nil {
			return "", errors.New("JSON must be an array of objects")
		}
		keys := map[string]bool{}
		for _, o := range objs {
			for k := range o {
				keys[k] = true
			}
		}
		cols := make([]string, 0, len(keys))
		for k := range keys {
			cols = append(cols, k)
		}
		sort.Strings(cols)
		var b bytes.Buffer
		w := csv.NewWriter(&b)
		w.Write(cols)
		for _, o := range objs {
			row := make([]string, len(cols))
			for i, c := range cols {
				if v, ok := o[c]; ok && v != nil {
					if s, ok := v.(string); ok {
						row[i] = s
					} else {
						j, _ := json.Marshal(v)
						row[i] = string(j)
					}
				}
			}
			w.Write(row)
		}
		w.Flush()
		data = b.Bytes()
	default:
		return "", errors.New("unsupported conversion")
	}
	out := UniquePath(outDir, stem+"."+target)
	return out, os.WriteFile(out, data, 0o644)
}

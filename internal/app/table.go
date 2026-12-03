package app

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"s3s/internal/config"
	"s3s/internal/s3"
	"s3s/internal/ui"
)

type remoteFile struct {
	Name   string
	Object s3.Object
}

func loadFiles(ctx context.Context, storage s3.Storage, cfg config.Config) ([]remoteFile, error) {
	objects, err := storage.List(ctx, cfg.ShareFolder)
	if err != nil {
		return nil, err
	}
	prefix := cfg.ShareFolder + "/"
	files := make([]remoteFile, 0, len(objects))
	for _, obj := range objects {
		name := strings.TrimPrefix(obj.Key, prefix)
		if name == "" || name == obj.Key {
			continue
		}
		files = append(files, remoteFile{Name: name, Object: obj})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func printFiles(out io.Writer, files []remoteFile) {
	if len(files) == 0 {
		return
	}
	nameWidth := utf8.RuneCountInString("NAME")
	sizeWidth := utf8.RuneCountInString("SIZE")
	sizes := make([]string, len(files))
	for i, file := range files {
		sizes[i] = ui.HumanBytes(file.Object.Size)
		if w := utf8.RuneCountInString(sizes[i]); w > sizeWidth {
			sizeWidth = w
		}
		if w := utf8.RuneCountInString(file.Name); w > nameWidth {
			nameWidth = w
		}
	}

	fmt.Fprintf(out, "%3s  %-*s  %*s  %s\n", "#", nameWidth, "NAME", sizeWidth, "SIZE", "MODIFIED")
	for i, file := range files {
		modified := file.Object.LastModified.Local().Format("2006-01-02 15:04")
		fmt.Fprintf(out, "%3d  %-*s  %*s  %s\n", i+1, nameWidth, file.Name, sizeWidth, sizes[i], modified)
	}
}

func totalSize(files []remoteFile) int64 {
	var total int64
	for _, file := range files {
		total += file.Object.Size
	}
	return total
}

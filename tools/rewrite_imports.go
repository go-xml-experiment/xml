// Rewrite only import paths in a temporary ecosystem checkout.
package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

func main() {
	root, target := os.Args[1], os.Args[2]
	replacementDir := filepath.Join(root, filepath.Dir(target))
	count := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (entry.Name() == ".git" || entry.Name() == "vendor" || path == replacementDir) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || filepath.Ext(path) != ".go" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, src, parser.ImportsOnly)
		if err != nil {
			return err
		}
		changed := false
		// Work backwards so offsets still refer to the original source.
		for _, spec := range slices.Backward(file.Imports) {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil || name != "encoding/xml" {
				continue
			}
			replacement := strconv.Quote(target)
			if spec.Name == nil {
				replacement = "xml " + replacement
			}
			start := files.PositionFor(spec.Path.Pos(), false).Offset
			src = slices.Replace(src, start, start+len(spec.Path.Value), []byte(replacement)...)
			changed = true
		}
		if changed {
			count++
			return os.WriteFile(path, src, 0644)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(count)
}

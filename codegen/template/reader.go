package template

import (
	"fmt"
	"go/token"
	"io/fs"
	"path"
	"strings"
)

// TemplateReader reads templates and partials from a provided filesystem.
type TemplateReader struct {
	FS fs.FS
}

const importLocalsPrefix = "{{/* import locals "

// ImportLocals returns the fixed Go local names listed in template headers,
// grouped by the generated package where they are used. Add fixed bindings
// from functions that use planned import qualifiers to the opening template
// comment, for example {{/* import locals transport: ctx result */ -}}.
// Include bindings in partials and in alternate template branches. Names
// chosen by the generator with knowledge of the package imports need no entry.
// Invalid headers and missing or unknown groups are generator bugs.
func (tr *TemplateReader) ImportLocals(groups ...string) map[string][]string {
	locals := make(map[string][]string, len(groups))
	for _, group := range groups {
		locals[group] = nil
	}
	err := fs.WalkDir(tr.FS, "templates", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(file, ".go.tpl") {
			return nil
		}
		content, err := fs.ReadFile(tr.FS, file)
		if err != nil {
			return err
		}
		header, _, err := splitImportLocals(string(content))
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if header == "" {
			return nil
		}
		group, list, found := strings.Cut(header, ":")
		names := strings.Fields(list)
		if !found || len(names) == 0 {
			return fmt.Errorf("invalid import locals header in %s", file)
		}
		if _, ok := locals[group]; !ok {
			return fmt.Errorf("unknown import locals group %q in %s", group, file)
		}
		for _, name := range names {
			if name == "_" || !token.IsIdentifier(name) {
				return fmt.Errorf("invalid import local %q in %s", name, file)
			}
		}
		locals[group] = append(locals[group], names...)
		return nil
	})
	if err != nil {
		panic(fmt.Sprintf("failed to read template import locals: %v", err))
	}
	for _, group := range groups {
		if len(locals[group]) == 0 {
			panic(fmt.Sprintf("missing template import locals for %q", group))
		}
	}
	return locals
}

// Read returns the template with the given name, optionally including partials.
// Partials are loaded from the 'partial' subdirectory and defined as named blocks.
func (tr *TemplateReader) Read(name string, partials ...string) string {
	var prefix string
	if len(partials) > 0 {
		partialDefs := make([]string, 0, len(partials))
		for _, partial := range partials {
			content := tr.read(path.Join("partial", partial))
			partialDefs = append(partialDefs,
				fmt.Sprintf("{{- define \"partial_%s\" }}\n%s{{- end }}", partial, content))
		}
		prefix = strings.Join(partialDefs, "\n")
	}
	content := tr.read(name)
	if prefix != "" {
		return prefix + "\n" + content
	}
	return content
}

// read returns the template without its import metadata and normalizes line
// endings consistently across platforms.
func (tr *TemplateReader) read(name string) string {
	content, err := fs.ReadFile(tr.FS, path.Join("templates", name)+".go.tpl")
	if err != nil {
		panic(fmt.Sprintf("failed to load template %s: %v", name, err))
	}
	_, source, err := splitImportLocals(strings.ReplaceAll(string(content), "\r\n", "\n"))
	if err != nil {
		panic(fmt.Sprintf("failed to load template %s: %v", name, err))
	}
	return source
}

// splitImportLocals strips the opening comment and its line ending, preserving
// any whitespace in the actual template, including the first line of partials.
func splitImportLocals(content string) (header, source string, err error) {
	metadata, found := strings.CutPrefix(content, importLocalsPrefix)
	if !found {
		return "", content, nil
	}
	header, source, closed := strings.Cut(metadata, "*/ -}}")
	if !closed || strings.TrimSpace(header) == "" {
		return "", "", fmt.Errorf("invalid import locals header")
	}
	return header, strings.TrimPrefix(source, "\n"), nil
}

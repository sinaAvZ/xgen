// Copyright 2020 - 2026 The xgen Authors. All rights reserved. Use of this
// source code is governed by a BSD-style license that can be found in the
// LICENSE file.

package xgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInlineComplexTypesWithSameElementName(t *testing.T) {
	schema := "<xs:schema xmlns:xs='http://www.w3.org/2001/XMLSchema'><xs:complexType name='book'><xs:sequence><xs:element name='Size'><xs:complexType><xs:attribute name='pages' type='xs:string'/></xs:complexType></xs:element></xs:sequence></xs:complexType><xs:complexType name='shirt'><xs:sequence><xs:element name='Size'><xs:complexType><xs:attribute name='chest' type='xs:string'/><xs:attribute name='length' type='xs:string'/></xs:complexType></xs:element></xs:sequence></xs:complexType></xs:schema>"
	cases := []struct {
		lang, ext string
		want      []string
	}{
		{"Go", ".go", []string{"type Size struct", "PagesAttr", "type ShirtSize struct", "ChestAttr", "LengthAttr", "*ShirtSize"}},
		{"Java", ".java", []string{"public class Size", "PagesAttr", "public class ShirtSize", "ChestAttr", "LengthAttr", "ShirtSize Size"}},
		{"TypeScript", ".ts", []string{"export class Size", "PagesAttr", "export class ShirtSize", "ChestAttr", "LengthAttr", "Size: ShirtSize"}},
		{"C", ".h", []string{"} Size;", "PagesAttr", "} ShirtSize;", "ChestAttr", "LengthAttr", "ShirtSize Size"}},
		{"Rust", ".rs", []string{"pub struct Size", "pub pages", "pub struct ShirtSize", "pub chest", "pub length", "pub size: ShirtSize"}},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			out, _ := parseInlineComplexTypeSchema(t, schema, tc.lang, tc.ext)
			for _, want := range tc.want {
				assert.Contains(t, out, want)
			}
		})
	}
}

func parseInlineComplexTypeSchema(t *testing.T, schema, lang, ext string) (string, *Options) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "schema.xsd")
	require.NoError(t, os.WriteFile(input, []byte(schema), 0o644))
	parser := NewParser(&Options{
		FilePath:            input,
		InputDir:            dir,
		OutputDir:           dir,
		Lang:                lang,
		IncludeMap:          make(map[string]bool),
		LocalNameNSMap:      make(map[string]string),
		NSSchemaLocationMap: make(map[string]string),
		ParseFileList:       make(map[string]bool),
		ParseFileMap:        make(map[string][]interface{}),
	})
	require.NoError(t, parser.Parse())
	out, err := os.ReadFile(input + ext)
	require.NoError(t, err)
	return string(out), parser
}

func TestInlineComplexTypeNaming(t *testing.T) {
	wrap := func(body string) string {
		return "<xs:schema xmlns:xs='http://www.w3.org/2001/XMLSchema'>" + body + "</xs:schema>"
	}
	parent := func(name, child string) string {
		return "<xs:complexType name='" + name + "'><xs:sequence>" + child + "</xs:sequence></xs:complexType>"
	}
	inline := func(attr string) string {
		return "<xs:element name='size'><xs:complexType><xs:attribute name='" + attr + "' type='xs:string'/></xs:complexType></xs:element>"
	}
	types := func(p *Options) map[string]*ComplexType {
		result := make(map[string]*ComplexType)
		for _, node := range p.ProtoTree {
			if c, ok := node.(*ComplexType); ok {
				result[c.Name] = c
			}
		}
		return result
	}

	t.Run("avoids existing names and preserves XML name", func(t *testing.T) {
		schema := wrap(parent("book", inline("pages")) + parent("shirt", inline("chest")) +
			"<xs:complexType name='ShirtSize'><xs:attribute name='other' type='xs:string'/></xs:complexType>")
		out, p := parseInlineComplexTypeSchema(t, schema, "Go", ".go")
		all := types(p)
		require.Contains(t, all, "ShirtSize2")
		assert.Equal(t, "ShirtSize2", all["shirt"].Elements[0].Type)
		assert.Equal(t, "size", all["shirt"].Elements[0].Name)
		i := strings.Index(out, "type ShirtSize2 struct")
		require.GreaterOrEqual(t, i, 0)
		block := strings.SplitN(out[i:], "\n}", 2)[0]
		assert.Contains(t, block, "`xml:\"size\"`")
	})

	t.Run("keeps identical inline types", func(t *testing.T) {
		_, p := parseInlineComplexTypeSchema(t, wrap(parent("book", inline("pages"))+parent("shirt", inline("pages"))), "Go", ".go")
		all := types(p)
		assert.Equal(t, "size", all["shirt"].Elements[0].Type)
		assert.NotContains(t, all, "ShirtSize")
	})

	t.Run("keeps inline types differing only in documentation", func(t *testing.T) {
		annotated := "<xs:element name='size'><xs:annotation><xs:documentation>Different documentation</xs:documentation></xs:annotation><xs:complexType><xs:attribute name='pages' type='xs:string'/></xs:complexType></xs:element>"
		_, p := parseInlineComplexTypeSchema(t, wrap(parent("book", inline("pages"))+parent("shirt", annotated)), "Go", ".go")
		all := types(p)
		assert.Equal(t, "size", all["shirt"].Elements[0].Type)
		assert.NotContains(t, all, "ShirtSize")
	})

	t.Run("distinguishes nested inline types", func(t *testing.T) {
		nested := func(attr string) string {
			return "<xs:element name='item'><xs:complexType><xs:sequence>" + inline(attr) + "</xs:sequence></xs:complexType></xs:element>"
		}
		_, p := parseInlineComplexTypeSchema(t, wrap(parent("book", nested("pages"))+parent("shirt", nested("chest"))), "Go", ".go")
		all := types(p)
		require.Contains(t, all, "ShirtItem")
		require.Contains(t, all, "ShirtItemSize")
		assert.Equal(t, "ShirtItem", all["shirt"].Elements[0].Type)
		assert.Equal(t, "ShirtItemSize", all["ShirtItem"].Elements[0].Type)
	})

	t.Run("keeps global type", func(t *testing.T) {
		schema := wrap(parent("book", inline("pages")) +
			"<xs:complexType name='size'><xs:attribute name='global' type='xs:string'/></xs:complexType>")
		_, p := parseInlineComplexTypeSchema(t, schema, "Go", ".go")
		all := types(p)
		require.Contains(t, all, "BookSize")
		require.Contains(t, all, "size")
		assert.Equal(t, "BookSize", all["book"].Elements[0].Type)
		assert.Equal(t, "global", all["size"].Attributes[0].Name)
	})
}

// Copyright 2020 - 2026 The xgen Authors. All rights reserved. Use of this
// source code is governed by a BSD-style license that can be found in the
// LICENSE file.

package xgen

import (
	"reflect"
	"strconv"
)

type inlineComplexType struct {
	parent *ComplexType
	index  int
	typ    *ComplexType
}

// equalIgnoringDocs compares the structure of two inline types. Differences
// only in documentation do not require generating a separate type.
func equalIgnoringDocs(a, b reflect.Value) bool {
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			if a.Type().Field(i).Name == "Doc" {
				continue
			}
			if !equalIgnoringDocs(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		for i := 0; i < a.Len(); i++ {
			if !equalIgnoringDocs(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.String:
		return a.String() == b.String()
	case reflect.Int:
		return a.Int() == b.Int()
	default:
		if a.CanInterface() && b.CanInterface() {
			return reflect.DeepEqual(a.Interface(), b.Interface())
		}
		return false
	}
}

// disambiguateInlineComplexTypes gives distinct nested inline complex types
// unique names when their element names collide. The first definition keeps
// its name unless a global definition uses the same name.
func (opt *Options) disambiguateInlineComplexTypes() {
	if len(opt.inlineComplexTypes) == 0 {
		return
	}
	links := make(map[*ComplexType]inlineComplexType)
	sharedFields := make(map[struct {
		parent *ComplexType
		index  int
	}]int)
	for _, link := range opt.inlineComplexTypes {
		links[link.typ] = link
		sharedFields[struct {
			parent *ComplexType
			index  int
		}{link.parent, link.index}]++
	}

	reserved := make(map[string]bool)
	winners := make(map[string]*ComplexType)
	globals := make(map[string]bool)
	for _, node := range opt.ProtoTree {
		if node == nil {
			continue
		}
		v := reflect.ValueOf(node)
		if v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
			if name := v.Elem().FieldByName("Name"); name.IsValid() && name.Kind() == reflect.String {
				reserved[genGoFieldName(name.String(), false)] = true
			}
		}
		if c, ok := node.(*ComplexType); ok && c != nil {
			if _, nested := links[c]; !nested {
				if !globals[c.Name] {
					winners[c.Name] = c
					globals[c.Name] = true
				}
			} else if winners[c.Name] == nil {
				winners[c.Name] = c
			}
		}
	}

	children := make(map[*ComplexType]map[int]*ComplexType)
	for _, link := range opt.inlineComplexTypes {
		if children[link.parent] == nil {
			children[link.parent] = make(map[int]*ComplexType)
		}
		children[link.parent][link.index] = link.typ
	}
	var same func(a, b *ComplexType) bool
	same = func(a, b *ComplexType) bool {
		if a == nil || b == nil {
			return false
		}
		nameA, nameB := a.Name, b.Name
		if a.inlineRenamed {
			nameA = a.originalInlineName
		}
		if b.inlineRenamed {
			nameB = b.originalInlineName
		}
		if nameA != nameB {
			return false
		}
		ac, bc := *a, *b
		ac.Name, bc.Name = "", ""
		ac.inlineRenamed, bc.inlineRenamed = false, false
		ac.originalInlineName, bc.originalInlineName = "", ""
		ac.Elements = append([]Element(nil), a.Elements...)
		bc.Elements = append([]Element(nil), b.Elements...)
		if len(children[a]) != len(children[b]) {
			return false
		}
		for i, child := range children[a] {
			other, ok := children[b][i]
			if !ok || i >= len(ac.Elements) || i >= len(bc.Elements) || !same(child, other) {
				return false
			}
			ac.Elements[i].Type, bc.Elements[i].Type = "", ""
		}
		return equalIgnoringDocs(reflect.ValueOf(ac), reflect.ValueOf(bc))
	}

	// The parser appends child types before their parents. Iterate backwards
	// so that a renamed parent contributes its new name to its children.
	for i := len(opt.ProtoTree) - 1; i >= 0; i-- {
		c, ok := opt.ProtoTree[i].(*ComplexType)
		if !ok || c == nil {
			continue
		}
		link, nested := links[c]
		if !nested || winners[c.Name] == c {
			continue
		}
		key := struct {
			parent *ComplexType
			index  int
		}{link.parent, link.index}
		if sharedFields[key] != 1 || link.index >= len(link.parent.Elements) {
			continue
		}
		field := &link.parent.Elements[link.index]
		if field.Name != c.Name {
			continue
		}
		winner := winners[c.Name]
		if _, winnerNested := links[winner]; winnerNested && same(winner, c) {
			continue
		}

		original := c.Name
		base := genGoFieldName(link.parent.Name, false) + genGoFieldName(original, false)
		name := base
		for n := 2; reserved[genGoFieldName(name, false)]; n++ {
			name = base + strconv.Itoa(n)
		}
		reserved[genGoFieldName(name, false)] = true
		c.Name = name
		c.inlineRenamed = true
		c.originalInlineName = original
		field.Type = name
	}
}

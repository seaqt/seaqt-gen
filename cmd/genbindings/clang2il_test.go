package main

import (
	"reflect"
	"testing"
)

func TestParseMethodTypes(t *testing.T) {
	type testCase struct {
		input          string
		expectReturn   CppParameter
		expectParams   []CppParameter
		expectNoexcept string
		expectErr      bool
	}

	cases := []testCase{
		{
			input:        "void (bool)",
			expectReturn: CppParameter{ParameterType: "void"},
			expectParams: []CppParameter{
				{ParameterType: "bool"},
			},
		},
		{
			input:        "bool (QList<QPair<Foo, Bar>>, QString)",
			expectReturn: CppParameter{ParameterType: "bool"},
			expectParams: []CppParameter{
				{ParameterType: "QList<QPair<Foo, Bar>>"},
				{ParameterType: "QString"},
			},
			// expectErr: true,
		},
		{
			input:        "bool (QList<QWidget*>)",
			expectReturn: CppParameter{ParameterType: "bool"},
			expectParams: []CppParameter{
				{ParameterType: "QList<QWidget*>"},
			},
		},

		{
			input:          "void () noexcept(Data::CanBeSmall)",
			expectReturn:   CppParameter{ParameterType: "void"},
			expectParams:   []CppParameter{},
			expectNoexcept: "noexcept(Data::CanBeSmall)",
		},
	}

	for _, tc := range cases {
		r, p, _ /* isConst */, noexcept, err := parseTypeString(tc.input)

		if tc.expectErr {
			if err == nil {
				t.Errorf("Test %q got error=nil but it was expected to fail", tc.input)
				continue
			}

		} else {
			if err != nil {
				t.Errorf("Test %q got error %v", tc.input, err)
				continue
			}

			if !reflect.DeepEqual(r, tc.expectReturn) {
				t.Errorf("Test %q\n-got return=%#v\n-expected  =%#v", tc.input, r, tc.expectReturn)
			}
			if !reflect.DeepEqual(p, tc.expectParams) {
				t.Errorf("Test %q\n-got params=%#v\n-expected  =%#v", tc.input, p, tc.expectParams)
			}
			if !reflect.DeepEqual(noexcept, tc.expectNoexcept) {
				t.Errorf("Test %q\n-got noexcept=%#v\n-noexcept  =%#v", tc.input, noexcept, tc.expectNoexcept)
			}
		}
	}
}

func TestParseInnerListTypes(t *testing.T) {
	l := parseSingleTypeString(`QList<QWidget*>`)

	tok, containerType, ok := l.QListOf()

	if !ok {
		t.Fatal("expected QListOf")
	}

	if !tok.Pointer {
		t.Error("expected pointer")
	}

	if tok.ParameterType != "QWidget" {
		t.Errorf("expected QWidget, got %q", tok.ParameterType)
	}

	if containerType != "QList" {
		t.Errorf("expected QList, got %q", containerType)
	}
}

func TestPointerDepth(t *testing.T) {
	for _, testCase := range []string{`char**`, `char * *`} {
		l := parseSingleTypeString(testCase)
		if l.ParameterType != "char" {
			t.Error("expected char")
		}
		if !l.Pointer {
			t.Error("expected pointer")
		}
		if l.PointerCount != 2 {
			t.Errorf("expected pointerCount=2, got %d", l.PointerCount)
		}
	}
}

func TestIsCopyMoveSpecialMember(t *testing.T) {
	mkNode := func(qualType string) *AstNode {
		return &AstNode{
			Kind: "CXXConstructorDecl",
			Inner: []*AstNode{{
				Kind:   "ParmVarDecl",
				Fields: map[string]interface{}{"type": map[string]interface{}{"qualType": qualType}},
			}},
		}
	}

	type testCase struct {
		qualType string
		isCopy   bool
		isMove   bool
	}

	cases := []testCase{
		// Implicit / user-declared copy constructor forms
		{"const QFoo &", true, false},
		{"const QFoo&", true, false},
		{"QFoo &", true, false},
		{"QFoo", true, false},
		// Move constructor forms
		{"QFoo &&", false, true},
		{"QFoo&&", false, true},
		// Inner classes
		{"const QTextLayout::FormatRange &", true, false},
		{"QTextLayout::FormatRange &&", false, true},
		// Not special members
		{"const QBar &", false, false},
		{"QFoo *", false, false},
		{"const QFoo *", false, false},
		{"QString", false, false},
	}

	className := "QFoo"
	for _, tc := range cases {
		node := mkNode(tc.qualType)
		if tc.qualType == "const QTextLayout::FormatRange &" || tc.qualType == "QTextLayout::FormatRange &&" {
			className = "QTextLayout::FormatRange"
		}
		isCopy, isMove := isCopyMoveSpecialMember(node, className)
		if isCopy != tc.isCopy || isMove != tc.isMove {
			t.Errorf("isCopyMoveSpecialMember(%q): got (%v, %v), want (%v, %v)",
				tc.qualType, isCopy, isMove, tc.isCopy, tc.isMove)
		}
	}

	// Zero or two parameters are never special members
	if isCopy, isMove := isCopyMoveSpecialMember(&AstNode{Kind: "CXXConstructorDecl"}, "QFoo"); isCopy || isMove {
		t.Errorf("zero params: got (%v, %v), want (false, false)", isCopy, isMove)
	}
	twoParams := &AstNode{
		Kind:  "CXXConstructorDecl",
		Inner: []*AstNode{mkNode("const QFoo &").Inner[0], mkNode("int").Inner[0]},
	}
	if isCopy, isMove := isCopyMoveSpecialMember(twoParams, "QFoo"); isCopy || isMove {
		t.Errorf("two params: got (%v, %v), want (false, false)", isCopy, isMove)
	}
}

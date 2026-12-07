package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSpecialMemberFlagsAgainstQtCache validates the special member flags against the real
// cached Qt 6.12 ASTs. Requires the local clang AST cache (cmd/genbindings/cachedir); skips otherwise.
func TestSpecialMemberFlagsAgainstQtCache(t *testing.T) {
	dir := "cachedir/qt6.12"
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no cache dir: %v", err)
	}

	type want struct {
		class   string
		prefix  string // name prefix for inner classes
		header  string // preferred header to take the record from
		copyC   bool
		copyA   bool
		moveC   bool
		moveA   bool
		del     bool
		nonTriv bool
	}

	cases := []want{
		// Ground truth from the Qt 6.12 headers/docs:
		// QSize: trivially copyable, trivial dtor
		{class: "QSize", header: "qsize.h", copyC: true, copyA: true, moveC: true, moveA: true, del: true, nonTriv: false},
		{class: "QObject", header: "qobject.h", copyC: false, copyA: false, moveC: false, moveA: false, del: true, nonTriv: true},
		{class: "QSaveFile", header: "qsavefile.h", copyC: false, copyA: false, moveC: false, moveA: false, del: true, nonTriv: true},
		{class: "QMutex", header: "qmutex.h", copyC: false, copyA: false, moveC: false, moveA: false, del: true, nonTriv: true},
		{class: "QThread", header: "qthread.h", copyC: false, copyA: false, moveC: false, moveA: false, del: true, nonTriv: true},
		// QScopedPointerPodDeleter: trivially copyable, trivial dtor
		{class: "QScopedPointerPodDeleter", header: "qscopedpointer.h", copyC: true, copyA: true, moveC: true, moveA: true, del: true, nonTriv: false},
		// QTextLayout::FormatRange: inner class, all special members usable, non-trivial dtor
		{class: "FormatRange", prefix: "QTextLayout::", header: "qtextlayout.h", copyC: true, copyA: true, moveC: true, moveA: true, del: true, nonTriv: true},
	}

	entries, _ := os.ReadDir(dir)
	gzFiles := []string{}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".filtered.json.gz") {
			gzFiles = append(gzFiles, e.Name())
		}
	}

	load := func(fn string) *AstNode {
		fh, err := os.Open(filepath.Join(dir, fn))
		if err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		defer fh.Close()
		f, err := gzip.NewReader(fh)
		if err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		defer f.Close()
		var root AstNode
		if err := json.NewDecoder(f).Decode(&root); err != nil {
			t.Fatalf("%s: decode: %v", fn, err)
		}
		return &root
	}

	findRecord := func(root *AstNode, class string) *AstNode {
		var found *AstNode
		var walk func(n *AstNode)
		walk = func(n *AstNode) {
			if found != nil {
				return
			}
			if n.Kind == "CXXRecordDecl" {
				if name, _ := n.Fields["name"].(string); name == class && n.Fields["definitionData"] != nil {
					found = n
				}
			}
			for _, c := range n.Inner {
				walk(c)
			}
		}
		walk(root)
		return found
	}

	for _, w := range cases {
		// Prefer the class's own header, fall back to any cached header
		var rec *AstNode
		var usedFile string
		for _, fn := range gzFiles {
			if strings.Contains(fn, "__"+w.header+".") {
				if r := findRecord(load(fn), w.class); r != nil {
					rec, usedFile = r, fn
					break
				}
			}
		}
		if rec == nil {
			for _, fn := range gzFiles {
				if r := findRecord(load(fn), w.class); r != nil {
					rec, usedFile = r, fn
					break
				}
			}
		}
		if rec == nil {
			t.Errorf("%s: complete record not found in cache", w.class)
			continue
		}

		c, err := processClassType(rec, w.prefix)
		if err != nil {
			t.Errorf("%s: processClassType: %v", w.class, err)
			continue
		}

		got := []string{fmt.Sprint(c.HasCopyCtor), fmt.Sprint(c.HasCopyAssign), fmt.Sprint(c.HasMoveCtor), fmt.Sprint(c.HasMoveAssign), fmt.Sprint(c.CanDelete), fmt.Sprint(c.HasNonTrivialDtor)}
		wantStr := []string{fmt.Sprint(w.copyC), fmt.Sprint(w.copyA), fmt.Sprint(w.moveC), fmt.Sprint(w.moveA), fmt.Sprint(w.del), fmt.Sprint(w.nonTriv)}
		match := true
		for i := range got {
			if got[i] != wantStr[i] {
				match = false
			}
		}
		if !match {
			t.Errorf("%s (from %s):\n  got:  copyCtor=%s copyAssign=%s moveCtor=%s moveAssign=%s canDelete=%s nonTrivDtor=%s\n  want: copyCtor=%s copyAssign=%s moveCtor=%s moveAssign=%s canDelete=%s nonTrivDtor=%s",
				w.class, usedFile, got[0], got[1], got[2], got[3], got[4], got[5],
				wantStr[0], wantStr[1], wantStr[2], wantStr[3], wantStr[4], wantStr[5])
		} else {
			fmt.Printf("%s (from %s): OK\n", w.class, usedFile)
		}
	}
}

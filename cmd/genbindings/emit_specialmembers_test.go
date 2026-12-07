package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const qtCacheDir = "cachedir/qt6.12"

const fixturePlainSrc = `#pragma once
class Plain {
public:
    Plain() = default;
    Plain(int x) : x(x) {}
    Plain(const Plain&) = default;
    Plain(Plain&&) = default;
    Plain& operator=(const Plain&) = default;
    Plain& operator=(Plain&&) = default;
    int value() const { return x; }
    void setValue(int v) { x = v; }
private:
    int x = 0;
};
`

const fixtureVirtCopySrc = `#pragma once
class VirtCopy {
public:
    VirtCopy() = default;
    VirtCopy(int x) : x(x) {}
    VirtCopy(const VirtCopy&) = default;
    VirtCopy(VirtCopy&&) = default;
    VirtCopy& operator=(const VirtCopy&) = default;
    VirtCopy& operator=(VirtCopy&&) = default;
    virtual ~VirtCopy() = default;
    virtual int value() const { return x; }
    void setValue(int v) { x = v; }
private:
    int x = 0;
};
`

// emitFixture runs the full parse->transform->emit pipeline on a synthetic
// header and returns the emitted C header, C++ implementation and Nim sources.
func emitFixture(t *testing.T, src string) (string, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.h")
	if err := os.WriteFile(fixture, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	ast, err := clangExec("clang", fixture, nil)
	if err != nil {
		t.Skipf("clang not available: %v", err)
	}
	parsed := &CppParsedHeader{Filename: fixture}
	parseHeader(ast, "", parsed)
	astTransformChildClasses(parsed)
	astTransformApplyQuirks("Test", parsed)
	astTransformOptional(parsed)
	astTransformOverloads(parsed)
	astTransformTypedefs(parsed)
	astTransformBlocklist(parsed)
	flushKnownTypes()
	addKnownTypes("Test", parsed)

	hs, err := emitBindingHeader(parsed, "fixture.h", "Test")
	if err != nil {
		t.Fatalf("emitBindingHeader: %v", err)
	}
	cs, err := emitBindingCpp(parsed, "fixture.h")
	if err != nil {
		t.Fatalf("emitBindingCpp: %v", err)
	}
	nimSrc, typesSrc, err := emitNim(parsed, "fixture.h", "Test", "test")
	if err != nil {
		t.Fatalf("emitNim: %v", err)
	}
	return hs, cs, nimSrc, typesSrc
}

// compileAndRunFixture writes the emitted C/C++ sources to a temp dir,
// compiles them with clang++ together with a test main, and runs the binary.
func compileAndRunFixture(t *testing.T, fixtureSrc, cHeader, cImpl, testMain string) {
	t.Helper()
	if _, err := exec.LookPath("clang++"); err != nil {
		t.Skip("clang++ not available")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fixture.h"), []byte(fixtureSrc), 0644); err != nil {
		t.Fatal(err)
	}
	// The emitted header includes "../libseaqt-runtime.h" - provide an empty stub
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "libseaqt-runtime.h"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gen_fixture.h"), []byte(cHeader), 0644); err != nil {
		t.Fatal(err)
	}
	cImpl = strings.Replace(cImpl, `#include <fixture.h>`, `#include "fixture.h"`, 1)
	if err := os.WriteFile(filepath.Join(dir, "gen_fixture.cpp"), []byte(cImpl), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_main.cpp"), []byte(testMain), 0644); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(dir, "test_bin")
	compile := exec.Command("clang++", "-std=c++17", "-I.", "-I..", "gen_fixture.cpp", "test_main.cpp", "-o", bin)
	compile.Dir = dir
	out, err := compile.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	run := exec.Command(bin)
	run.Dir = dir
	out, err = run.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
}

const testMainPlain = `#include "gen_fixture.h"
#include <cassert>
#include <cstdio>

int main() {
    Plain* a = Plain_new_x(42);
    assert(a != nullptr);
    assert(Plain_value(a) == 42);

    Plain* b = Plain_new_copy(a);
    assert(b != nullptr);
    assert(Plain_value(b) == 42);
    Plain_setValue(b, 7);
    assert(Plain_value(a) == 42); // independent state

    Plain* c = Plain_new_move(b);
    assert(c != nullptr);
    assert(Plain_value(c) == 7);

    Plain_copyAssign(c, a);
    assert(Plain_value(c) == 42);

    Plain_moveAssign(c, c); // self-assignment guard
    assert(Plain_value(c) == 42);
    Plain_moveAssign(c, b);
    assert(Plain_value(c) == 7);

    Plain_delete(a);
    Plain_delete(b);
    Plain_delete(c);
    return 0;
}
`

const testMainVirtCopy = `#include "gen_fixture.h"
#include <cassert>
#include <cstdio>

static int my_value(const VirtualVirtCopy* self) { return 100; }

// Single non-virtual inheritance: the base subobject is at offset 0
static const VirtCopy* base(const VirtualVirtCopy* p) { return reinterpret_cast<const VirtCopy*>(p); }
static VirtCopy* base_mut(VirtualVirtCopy* p) { return reinterpret_cast<VirtCopy*>(p); }

int main() {
    VirtCopy_VTable vtbl_base = { .destructor = nullptr, .value = nullptr };
    VirtCopy_VTable vtbl_override = { .destructor = nullptr, .value = my_value };

    VirtualVirtCopy* a = VirtCopy_new(&vtbl_base, 0);
    assert(a != nullptr);
    VirtCopy_setValue(base_mut(a), 42);
    assert(VirtCopy_value(base(a)) == 42);

    // Copy ctor: state is copied, independent
    VirtualVirtCopy* b = VirtCopy_new_copy(&vtbl_base, 0, a);
    assert(b != nullptr);
    assert(VirtCopy_value(base(b)) == 42);
    VirtCopy_setValue(base_mut(b), 7);
    assert(VirtCopy_value(base(b)) == 7);
    assert(VirtCopy_value(base(a)) == 42);

    // Copy ctor with a different vtable: state copied, override active
    VirtualVirtCopy* c = VirtCopy_new_copy(&vtbl_override, 0, a);
    assert(c != nullptr);
    assert(VirtCopy_value(base(c)) == 100);

    // Move ctor
    VirtualVirtCopy* d = VirtCopy_new_move(&vtbl_base, 0, b);
    assert(d != nullptr);
    assert(VirtCopy_value(base(d)) == 7);

    // Copy assign: base state copied, own vtable kept
    VirtCopy_copyAssign(d, a);
    assert(VirtCopy_value(base(d)) == 42);

    // Move assign: base state moved, own vtable kept (incl. self-assignment)
    VirtCopy_moveAssign(d, d);
    assert(VirtCopy_value(base(d)) == 42);
    VirtCopy_moveAssign(d, c);
    assert(VirtCopy_value(base(d)) == 42);

    VirtCopy_delete(base_mut(a));
    VirtCopy_delete(base_mut(b));
    VirtCopy_delete(base_mut(c));
    VirtCopy_delete(base_mut(d));
    return 0;
}
`

func TestEmitSpecialMembersPlain(t *testing.T) {
	hs, cs, _, typesSrc := emitFixture(t, fixturePlainSrc)

	for _, want := range []string{
		"Plain* Plain_new_copy(const Plain* other);",
		"Plain* Plain_new_move(Plain* other);",
		"void Plain_copyAssign(Plain* self, const Plain* other);",
		"void Plain_moveAssign(Plain* self, Plain* other);",
	} {
		if !strings.Contains(hs, want) {
			t.Errorf("C header missing: %s", want)
		}
	}
	if !strings.Contains(cs, "return new (std::nothrow) Plain(std::move(*other));") {
		t.Error("C++ impl missing nothrow move ctor")
	}
	if !strings.Contains(typesSrc, "proc `=copy`(dest: var Plain, source: Plain) =") {
		t.Error("Nim types missing real =copy")
	}
	if !strings.Contains(typesSrc, "dest.h = fcPlain_new_copy(source.h)") {
		t.Error("Nim =copy does not call the C ABI copy ctor")
	}

	compileAndRunFixture(t, fixturePlainSrc, hs, cs, testMainPlain)
}

func TestEmitSpecialMembersVtable(t *testing.T) {
	hs, cs, _, typesSrc := emitFixture(t, fixtureVirtCopySrc)

	for _, want := range []string{
		"VirtualVirtCopy* VirtCopy_new_copy(const VirtCopy_VTable* vtbl, size_t vdata, const VirtualVirtCopy* other);",
		"VirtualVirtCopy* VirtCopy_new_move(const VirtCopy_VTable* vtbl, size_t vdata, VirtualVirtCopy* other);",
	} {
		if !strings.Contains(hs, want) {
			t.Errorf("C header missing: %s", want)
		}
	}
	// The subclass gets delegating ctors taking the vtable from the parameter
	if !strings.Contains(cs, "VirtualVirtCopy(const VirtualVirtCopy& other, const VirtCopy_VTable* vtbl) : VirtCopy(other), vtbl(vtbl) {}") {
		t.Error("subclass missing delegating copy ctor")
	}
	if !strings.Contains(cs, "VirtualVirtCopy(VirtualVirtCopy&& other, const VirtCopy_VTable* vtbl) : VirtCopy(std::move(other)), vtbl(vtbl) {}") {
		t.Error("subclass missing delegating move ctor")
	}
	// Assignments must only touch the base subobject
	if !strings.Contains(cs, "static_cast<VirtCopy&>(*self) = *static_cast<const VirtCopy*>(other);") {
		t.Error("copyAssign does not preserve the vtable pointer")
	}
	// Vtable classes keep =copy {.error.} (lifetime semantics need separate work)
	if !strings.Contains(typesSrc, "proc `=copy`(dest: var VirtCopy, source: VirtCopy) {.error.}") {
		t.Error("Nim vtable class should keep =copy {.error.}")
	}

	compileAndRunFixture(t, fixtureVirtCopySrc, hs, cs, testMainVirtCopy)
}

// TestEmitSpecialMembersQtCache checks the emitted C ABI declarations against
// the real cached Qt 6.12 ASTs. Requires the local clang AST cache
// (cmd/genbindings/cachedir); skips otherwise.
func TestEmitSpecialMembersQtCache(t *testing.T) {
	if _, err := os.Stat(qtCacheDir); err != nil {
		t.Skipf("no cache dir: %v", err)
	}
	CacheSubdir = "qt6.12"

	type want struct {
		header string
		class  string
		// expected C ABI declarations (empty = none)
		decls []string
	}

	cases := []want{
		// Trivially copyable: all four special members
		{header: "qsize.h", class: "QSize", decls: []string{
			"QSize* QSize_new_copy(const QSize* other);",
			"QSize* QSize_new_move(QSize* other);",
			"void QSize_copyAssign(QSize* self, const QSize* other);",
			"void QSize_moveAssign(QSize* self, QSize* other);",
		}},
		// QObject: copy and move deleted - nothing emitted
		{header: "qobject.h", class: "QObject", decls: nil},
		// QSignalBlocker (child class): move-only in Qt 6
		{header: "qobject.h", class: "QSignalBlocker", decls: []string{
			"QSignalBlocker* QSignalBlocker_new_move(QSignalBlocker* other);",
			"void QSignalBlocker_moveAssign(QSignalBlocker* self, QSignalBlocker* other);",
		}},
		// QIODeviceBase: copyable, no overridable virtuals
		{header: "qiodevicebase.h", class: "QIODeviceBase", decls: []string{
			"QIODeviceBase* QIODeviceBase_new_copy(const QIODeviceBase* other);",
			"void QIODeviceBase_copyAssign(QIODeviceBase* self, const QIODeviceBase* other);",
		}},
		// QFile: non-copyable, non-movable - nothing emitted
		{header: "qfile.h", class: "QFile", decls: nil},
		// QSaveFile: non-copyable, non-movable - nothing emitted
		{header: "qsavefile.h", class: "QSaveFile", decls: nil},
	}

	// Load and parse all needed headers (plus their base classes)
	headers := []string{}
	seen := map[string]bool{}
	for _, w := range cases {
		hdr := "/opt/Qt/6.12.1/gcc_64/include/QtCore/" + w.header
		if !seen[hdr] {
			seen[hdr] = true
			headers = append(headers, hdr)
		}
	}
	// Base classes for the inheritance lookups
	for _, extra := range []string{"qfiledevice.h", "qiodevice.h", "qiodevicebase.h"} {
		hdr := "/opt/Qt/6.12.1/gcc_64/include/QtCore/" + extra
		if !seen[hdr] {
			seen[hdr] = true
			headers = append(headers, hdr)
		}
	}

	parsedHeaders := make([]*CppParsedHeader, 0, len(headers))
	for _, header := range headers {
		ast, err := readCache(header)
		if err != nil {
			t.Skipf("no cache for %s: %v", header, err)
		}
		parsed := &CppParsedHeader{Filename: header}
		parseHeader(ast, "", parsed)
		astTransformChildClasses(parsed)
		astTransformApplyQuirks("QtCore", parsed)
		astTransformOptional(parsed)
		astTransformOverloads(parsed)
		astTransformTypedefs(parsed)
		astTransformBlocklist(parsed)
		parsedHeaders = append(parsedHeaders, parsed)
	}
	flushKnownTypes()
	for _, parsed := range parsedHeaders {
		addKnownTypes("QtCore", parsed)
	}

	byHeader := map[string]*CppParsedHeader{}
	for _, parsed := range parsedHeaders {
		byHeader[parsed.Filename] = parsed
	}

	for _, w := range cases {
		parsed := byHeader["/opt/Qt/6.12.1/gcc_64/include/QtCore/"+w.header]
		hs, err := emitBindingHeader(parsed, "test.h", "QtCore")
		if err != nil {
			t.Errorf("%s: emitBindingHeader: %v", w.header, err)
			continue
		}
		for _, decl := range w.decls {
			if !strings.Contains(hs, decl) {
				t.Errorf("%s (%s): C header missing: %s", w.header, w.class, decl)
			}
		}
		// Negative check: no unexpected special member decls for this class
		if len(w.decls) == 0 {
			for _, part := range []string{w.class + "_new_copy", w.class + "_new_move", w.class + "_copyAssign", w.class + "_moveAssign"} {
				if strings.Contains(hs, part) {
					t.Errorf("%s (%s): unexpected declaration containing %s", w.header, w.class, part)
				}
			}
		}
	}
}

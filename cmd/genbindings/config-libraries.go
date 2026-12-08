package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrNoVersionSpecified = errors.New("Qt version must be specified (use -version=5.15 etc)")
)

func ProcessLibraries(clangBin, outDir, extraLibsDir string, majorMinor string) {
	if majorMinor == "" {
		panic(ErrNoVersionSpecified)
	}

	parts := strings.SplitN(majorMinor, ".", 2)
	major := parts[0]

	CacheSubdir = "qt" + majorMinor

	if major == "5" {
		buildQt5(clangBin, outDir, extraLibsDir, majorMinor)
	} else if major == "6" {
		buildQt6(clangBin, outDir, extraLibsDir, majorMinor)
	} else {
		panic("unsupported qt version: " + majorMinor)
	}
}

func buildQt5(clangBin, outDir, extraLibsDir, majorMinor string) {
	flushKnownTypes()
	InsertTypedefs(false)

	qt5Include := os.Getenv("QT5_INCLUDE")
	if qt5Include == "" {
		qt5Include = "/usr/include/x86_64-linux-gnu/qt5"
	}

	qtDir := filepath.Join(outDir, "seaqt-"+majorMinor)
	seaqtDir := filepath.Join(qtDir, "seaqt")

	os.RemoveAll(seaqtDir)

	modules := []string{
		// https://doc.qt.io/qt-5/qtmodules.html#qt-essentials
		"Core", "Gui", "Widgets", "Network", "Multimedia", "MultimediaWidgets",
		"Sql",

		// https://doc.qt.io/qt-5/qtmodules.html#qt-add-ons
		"PrintSupport", "Script", "Svg", "WebChannel", "WebSockets",
		"WebEngineCore", "WebEngineWidgets",

		// OpenGL is deprecated

		"Pdf", "PdfWidgets", "Positioning",

		// TODO Not sure where these are from :)
		"WebKit", "WebKitWidgets",

		// Tools
		// TODO(build fails) "Designer", "UiPlugin", "UiTools",
	}
	for _, lib := range modules {
		generate(
			"Qt"+lib, "Qt5"+lib,
			[]string{filepath.Join(qt5Include, "Qt"+lib)},
			clangBin, "", seaqtDir,
		)
	}
}

func buildQt6(clangBin, outDir, extraLibsDir, majorMinor string) {
	flushKnownTypes()
	InsertTypedefs(true)

	qt6Include := os.Getenv("QT6_INCLUDE")
	if qt6Include == "" {
		qt6Include = "/usr/include/x86_64-linux-gnu/qt6"
	}

	qtDir := filepath.Join(outDir, "seaqt-"+majorMinor)
	seaqtDir := filepath.Join(qtDir, "seaqt")

	os.RemoveAll(seaqtDir)

	modules := []string{
		"Core", "Gui", "Widgets", "Network", "Multimedia", "MultimediaWidgets",
		"Sql",

		"PrintSupport", "Svg", "SvgWidgets", "SpatialAudio", "WebChannel", "WebSockets",
		"WebEngineCore", "WebEngineWidgets",

		"Pdf", "PdfWidgets", "Positioning",

		"StateMachine",

		"Designer", "UiPlugin", "UiTools",

		"Qml",
	}

	for _, lib := range modules {
		generate(
			"Qt"+lib, "Qt6"+lib,
			[]string{filepath.Join(qt6Include, "Qt"+lib)},
			clangBin, "--std=c++17", seaqtDir,
		)
	}
}

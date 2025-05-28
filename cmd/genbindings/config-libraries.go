package main

import (
	"os"
	"path/filepath"
)

func ProcessLibraries(clangBin, outDir, extraLibsDir string) {
	buildQt5(clangBin, outDir, extraLibsDir)
	buildQt6(clangBin, outDir, extraLibsDir)
}

func buildQt5(clangBin, outDir, extraLibsDir string) {
	flushKnownTypes()
	InsertTypedefs(false)

	majorMinor := "5.15"
	CacheSubdir = "qt" + majorMinor
	qtDir := filepath.Join(outDir, "seaqt-"+majorMinor)
	seaqtDir := filepath.Join(qtDir, "seaqt")
	os.RemoveAll(seaqtDir)

	// TODO more modules, ideally via command-line support instead of this file
	// Must be processed in topological dependency order - loosely based on miqt
	// but without external modules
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
			[]string{"/usr/include/x86_64-linux-gnu/qt5/Qt" + lib},
			clangBin, "", seaqtDir,
		)
	}
}

func buildQt6(clangBin, outDir, extraLibsDir string) {
	flushKnownTypes()
	InsertTypedefs(true)

	majorMinor := "6.4"
	CacheSubdir = "qt" + majorMinor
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
			[]string{"/usr/include/x86_64-linux-gnu/qt6/Qt" + lib},
			clangBin, "--std=c++17", seaqtDir,
		)

	}
}

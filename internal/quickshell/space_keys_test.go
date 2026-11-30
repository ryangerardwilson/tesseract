package quickshell

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The stubs stand in for Quickshell.Io and the stage, so the navigator's
// keys run offscreen: no command starts and no compositor is reached. Each
// Process that would start is recorded in runs.js instead.
var spaceKeyStubs = map[string]string{
	"stubs/Quickshell/Io/qmldir": "module Quickshell.Io\nProcess 1.0 Process.qml\nStdioCollector 1.0 StdioCollector.qml\n",
	"stubs/Quickshell/Io/runs.js": `.pragma library
var started = [];
`,
	"stubs/Quickshell/Io/Process.qml": `import QtQuick
import "runs.js" as Runs

QtObject {
    property bool running: false
    property var command: []
    property QtObject stdout

    onRunningChanged: {
        if (running) {
            Runs.started.push(command.slice());
            running = false;
        }
    }
}
`,
	"stubs/Quickshell/Io/StdioCollector.qml": `import QtQuick

QtObject {
    property string text: ""

    signal streamFinished()
}
`,
	"SpaceStage.qml": `import QtQuick

Item {
    property var workspaces: []
    property int activeId: 0
    property int column: 0
    property int chosenLayer: 0
    property int columnSteps: 0
    property int layerSteps: 0
    property bool loading: true
    property bool carrying: false
    property bool keysShown: false
    property int screenPin: 0
    property real voidOpacity: 1

    signal rushed()

    function arrive() {
    }

    function rushIn() {
    }
}
`,
	"tst_space_keys.qml": `import QtQuick
import QtTest
import "stubs/Quickshell/Io/runs.js" as Runs

TestCase {
    name: "SpaceKeys"

    SpaceNavigator {
        id: navigator

        command: "tesseract"
    }

    function press(key, modifiers, text) {
        const event = {
            "key": key,
            "modifiers": modifiers || Qt.NoModifier,
            "text": text || "",
            "isAutoRepeat": false,
            "accepted": false
        };
        navigator.handleKey(event);
        return event;
    }

    function pins() {
        return Runs.started.filter((command) => {
            return command[1] === "display" && command[2] === "pin";
        });
    }

    function init() {
        navigator.keysShown = false;
        navigator.carried = null;
        navigator.confirming = false;
        navigator.applyList(JSON.stringify({
            "active": 2,
            "workspaces": [{
                "id": 1,
                "name": "1",
                "layers": []
            }, {
                "id": 2,
                "name": "2",
                "layers": [{
                    "address": "0x2a"
                }, {
                    "address": "0x2b"
                }]
            }, {
                "id": 3,
                "name": "3",
                "layers": [{
                    "address": "0x3a"
                }]
            }]
        }));
        Runs.started.length = 0;
    }

    function test_open_reads_the_pin() {
        navigator.open();
        compare(Runs.started.length, 2);
        compare(Runs.started[1], ["tesseract", "display", "status"]);
    }

    function test_bare_c_pins_the_selected_workspace_and_stays_open() {
        let closed = 0;
        const count = () => {
            closed++;
        };
        navigator.finished.connect(count);
        navigator.closeRequested.connect(count);
        navigator.hideRequested.connect(count);
        const event = press(Qt.Key_C, Qt.NoModifier, "c");
        verify(event.accepted);
        compare(Runs.started, [["tesseract", "display", "pin", "2"]]);
        press(Qt.Key_L, Qt.NoModifier, "l");
        press(Qt.Key_C, Qt.NoModifier, "c");
        compare(pins().length, 2);
        compare(pins()[1], ["tesseract", "display", "pin", "3"]);
        compare(closed, 0);
        verify(!navigator.confirming);
    }

    function test_c_with_a_modifier_pins_nothing() {
        for (const held of [Qt.ShiftModifier, Qt.ControlModifier, Qt.AltModifier, Qt.MetaModifier, Qt.ControlModifier | Qt.ShiftModifier])
            verify(!press(Qt.Key_C, held, "c").accepted);
        compare(Runs.started.length, 0);
    }

    function test_c_with_the_keys_modal_open_pins_nothing() {
        press(Qt.Key_Question, Qt.ShiftModifier, "?");
        verify(navigator.keysShown);
        press(Qt.Key_C, Qt.NoModifier, "c");
        compare(Runs.started.length, 0);
        verify(navigator.keysShown);
        press(Qt.Key_Question, Qt.ShiftModifier, "?");
        press(Qt.Key_C, Qt.NoModifier, "c");
        compare(pins().length, 1);
    }

    function test_c_with_a_window_carried_pins_nothing() {
        press(Qt.Key_S, Qt.NoModifier, "s");
        verify(navigator.carrying);
        press(Qt.Key_C, Qt.NoModifier, "c");
        press(Qt.Key_L, Qt.NoModifier, "l");
        press(Qt.Key_C, Qt.NoModifier, "c");
        compare(Runs.started.length, 0);
        verify(navigator.carrying);
    }

    function test_the_pin_command_reply_marks_the_pinned_workspace() {
        navigator.applyPin("pin 3\n");
        compare(navigator.screenPin, 3);
        navigator.applyPin("mirror\n");
        compare(navigator.screenPin, 0);
        navigator.applyPin("");
        compare(navigator.screenPin, 0);
    }
}
`,
}

// qt6TestRunner finds the Qt 6 qmltestrunner. A bare qmltestrunner on PATH
// can be the Qt 5 one, which cannot load these files.
func qt6TestRunner() string {
	for _, name := range []string{"qmltestrunner6", "qmltestrunner-qt6", "/usr/lib/qt6/bin/qmltestrunner", "/usr/lib64/qt6/bin/qmltestrunner", "/usr/lib/x86_64-linux-gnu/qt6/bin/qmltestrunner"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

// TestSpaceNavigatorKeysPinOnBareC drives the real SpaceNavigator.qml through
// handleKey: bare c starts `display pin` on the selected workspace and the
// navigator stays open, and a modifier, the ? modal, or a carried window
// starts nothing.
func TestSpaceNavigatorKeysPinOnBareC(t *testing.T) {
	runner := qt6TestRunner()
	if runner == "" {
		t.Skip("the Qt 6 qmltestrunner is not installed")
	}
	dir := t.TempDir()
	navigator, err := os.ReadFile(filepath.Join("..", "..", "quickshell", "space-navigator", "SpaceNavigator.qml"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"SpaceNavigator.qml": string(navigator)}
	for name, text := range spaceKeyStubs {
		files[name] = text
	}
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(runner, "-input", filepath.Join(dir, "tst_space_keys.qml"), "-import", filepath.Join(dir, "stubs"))
	cmd.Env = append(os.Environ(), "QT_QPA_PLATFORM=offscreen")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("qmltestrunner: %v\n%s", err, out)
	}
}

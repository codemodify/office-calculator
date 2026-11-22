"""office-calculator on Windows 11, run by goframework's tools/pretry.py
--steps w11 (its docstring says what `s` gives): the daemon in a fresh home
in the desktop session; the desktop UI opens within the screen and works
out 12+34 (=46 in the window); the terminal UI in Windows' default terminal
(Windows Terminal: its picture); the page in w11's Edge with its keypad.
The calculator asks no destructive question (nothing it does loses data:
Undo takes anything back), so there is no question to check here.

    python3 ~/go/src/goframework.io/tools/pretry.py office-calculator --steps w11
"""

import time

PAGE = "http://127.0.0.1:50111/"


def terminal(s, program, home, args=()):
    """A terminal UI started as a person starts it (Start-Process: a console
    program gets Windows' default terminal, Windows Terminal on Windows 11),
    in the desktop session; its pid and its terminal's window, once drawn."""
    argument = f" -ArgumentList '{' '.join(args)}'" if args else ""
    code, out = s.call("powershell.exe", ["-NoProfile", "-Command",
                                          f"(Start-Process -FilePath '{s.bins}\\{program}.exe'{argument} -PassThru).Id"], home=home)
    s.check(code == 0 and out.strip().isdigit(), f"{program} started", out[-300:])
    pid = int(out.strip())

    def window():
        hosts = [int(p) for p in s.ps("(Get-Process WindowsTerminal, conhost -ErrorAction SilentlyContinue).Id").split()]
        found = [w for w in s.windows(hosts) if w["frame"][2] > 200]
        return found[-1] if found else None
    w = s.wait("its terminal's window", window, timeout=30)
    time.sleep(3)  # its first screen drawn
    alive = s.ps(f"if (Get-Process -Id {pid} -ErrorAction SilentlyContinue) {{ 'alive' }}")
    s.check("alive" in alive, f"{program} runs in its terminal")
    s.note(f"{program}: in {w['caption']!r} at {w['frame']}")
    return {"pid": pid, **w}


def owned_dialog(s, gui, dialog, what):
    """The owned dialog window wears its owner's frame (goframework R370,
    the owner's answer "Owner's frame"): one caption, the toolkit's, as its
    owner's (the frame round the client the same as the main window's), a
    close button alone, no system menu (Windows' own caption's)."""
    main = gui.window()

    def insets(w):
        fx, fy, fw, fh = w["frame"]
        cx, cy, cw, ch = w["client"]
        return (cx - fx, cy - fy, fx + fw - cx - cw, fy + fh - cy - ch)
    s.check(insets(dialog) == insets(main), f"{what}: the owner's frame (the frame round the client as the main window's)",
            f"dialog {insets(dialog)}, main {insets(main)}")
    nodes = gui.tree()
    roots = [n for n in nodes if len(n["path"]) == 1 and n["name"] == dialog["caption"]]
    s.check(roots, f"{what}: its window in the accessibility tree", [n["name"] for n in nodes if len(n["path"]) == 1])
    if not roots:
        return
    mine = [n for n in nodes if n["path"][0] == roots[0]["path"][0]]
    names = [(n["role"], n["name"]) for n in mine]
    s.check(not [n for n in mine if n["role"] in ("menubar", "menu", "menuitem") and n["name"].startswith("System")],
            f"{what}: no system menu", [x for x in names if x[0] in ("menubar", "menu", "menuitem")])
    s.check(not [n for n in mine if n["role"] == "button" and n["name"] in ("Minimize", "Maximize", "Restore")],
            f"{what}: no minimize or maximize", names[:30])
    s.check(len([n for n in mine if n["role"] == "titlebar"]) <= 1, f"{what}: one caption", names[:30])


def smoke(s):
    me = s.home("me")
    gui = None

    with s.step("daemon starts in a fresh home", critical=True):
        s.program("daemon", "office-calculatord", home=me)
        s.wait_port(50110, timeout=30)
    with s.step("GUI: the window opens", critical=True, timeout=90):
        gui = s.gui("gui", "office-calculator-gui", home=me)
        s.wait("the keypad", lambda: len([n for n in gui.tree() if n["role"] == "button" and n["box"][2] > 0]) >= 10, timeout=20,
               seen=lambda: [n["name"] for n in gui.tree() if n["role"] == "button"][:40])
        gui.dump("first")
    with s.step("GUI: its window fits the screen"):
        gui.shot("main")
        # the whole screen: the taskbar shows the window's icon, the app's
        # (the owner's pick, 2026-11-21)
        gui.shot("screen-icon", window="screen")
    with s.step("GUI: 12+34 Return shows 46", timeout=60):
        gui.type("12+34", window=gui.window())
        gui.key("Return")
        s.wait("46 in the window", lambda: any("46" in t for t in gui.texts()), timeout=10, seen=lambda: gui.texts()[:30])
        gui.shot("sum")

    with s.step("GUI: Settings opens a window of its own in the calculator's frame (R370: one caption, close alone, no system menu)", timeout=60):
        main = gui.window()
        gui.press("Settings")
        dialog = s.wait("the Settings window", lambda: [w for w in gui.windows() if w["id"] != main["id"]], timeout=15,
                        seen=lambda: [w["caption"] for w in gui.windows()])[0]
        time.sleep(1)  # its frame drawn
        gui.shot("settings", window="all")
        owned_dialog(s, gui, dialog, "Settings")
        gui.key("Escape", window=dialog)
        time.sleep(2)
        if any(w["caption"] == dialog["caption"] for w in gui.windows()):  # Escape not taken: its own Close button
            nodes = gui.tree()
            at = [n["path"][0] for n in nodes if len(n["path"]) == 1 and n["name"] == dialog["caption"]]
            close = [n for n in nodes if at and n["path"][0] == at[0] and n["role"] == "button" and n["name"] == "Close"]
            if close:
                gui.act(close[-1])
        # the Settings window gone (another of the program's, a tooltip's
        # with no caption, may come and go)
        s.wait("Settings closed", lambda: not any(w["caption"] == dialog["caption"] for w in gui.windows()), timeout=10,
               seen=lambda: [w["caption"] for w in gui.windows()])

    with s.step("TUI: the terminal UI opens in Windows' terminal (Windows Terminal, the default)", timeout=90):
        tui = terminal(s, "office-calculator-tui", me)
        s.shot("tui-main", box=tui["frame"])

    with s.step("web: the page opens in Edge, its keypad", timeout=180):
        s.program("wui", "office-calculator-wui", home=me)
        s.wait_port(50111, timeout=30)
        dom = s.page(PAGE, "wui-main")
        s.check('id="keypad"' in dom and 'id="display"' in dom, "the page's display and keypad", dom[-600:])

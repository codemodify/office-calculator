"""office-calculator's smoke in the desktop VM, run by goframework's
tools/pretry.py (its docstring says what `s` gives): the daemon, the
desktop UI in a real window, the terminal UI in a real terminal, the web
UI in Chromium, one calculator for all of them, as a person uses it in a
first session. What is done in one UI is checked in another (the web
page's display and status, read from its document). Every GUI picture
checks that the window fits the screen and, unless the step grows it on
purpose, keeps its first size.

Run it with the rest of the gate:
    python3 ~/go/src/goframework.io/tools/pretry.py office-calculator
"""

import json
import tempfile
import time
from pathlib import Path

PAGE = "http://127.0.0.1:50111/"


# ---- the window's frame, logged for the framework (goframework R266) ----------
# The calculator's window has mapped with the desktop's frame and turned the
# toolkit's at its first toggle under sway; a plain window keeps its frame
# (desk TestTheFrameAWindowMapsWithIsKept). What the frame is, as the
# compositor tells it, when the window maps and after its first toggle,
# under sway and KWin, goes to out/r266-frames.jsonl.

def frame_record(s, where, what, **fields):
    record = dict({"where": where, "what": what, "t": round(time.time(), 2)}, **fields)
    with open(s.out / "r266-frames.jsonl", "a") as log:
        log.write(json.dumps(record) + "\n")
    s.note(f"R266 {where}: {what}: " + json.dumps(fields)[:300])


def sway_frame(s, gui, what):
    """The GUI's window as sway has it: its border (normal: sway's frame;
    csd: the program's own), the frame, the client's rectangle in it, the
    title's, the size the program asked for."""
    node = None

    def walk(n):
        nonlocal node
        if n.get("pid") == gui.pid and n.get("type") in ("con", "floating_con") and node is None:
            node = n
        for child in n.get("nodes", []) + n.get("floating_nodes", []):
            walk(child)
    try:
        walk(json.loads(s.session.msg("-t", "get_tree", "-r").stdout or "{}"))
    except Exception as error:  # the log is for the framework; the gate goes on
        frame_record(s, "sway", what, error=str(error))
        return
    if node is None:
        frame_record(s, "sway", what, error="no window")
        return
    frame_record(s, "sway", what, border=node.get("border"), shell=node.get("shell"), rect=node.get("rect"),
                 window_rect=node.get("window_rect"), deco_rect=node.get("deco_rect"), geometry=node.get("geometry"),
                 focused=node.get("focused"))


def decoration_lines(program):
    """The GUI's own words about its frame, from its log."""
    try:
        return [line for line in program.output().splitlines() if "decoration" in line.lower()][-6:]
    except OSError:
        return []


def text(page, selector):
    return page.eval(f"document.querySelector({selector!r})?.textContent ?? null")


def smoke(s):
    me = s.home("me")
    page = gui = tui = None

    with s.step("daemon starts in an empty home", critical=True):
        s.program("daemon", "office-calculatord", home=me)
        s.wait_port(50110)
    with s.step("web UI's server starts", critical=True):
        s.program("wui-server", "office-calculator-wui", home=me)
        s.wait_port(50111)
    with s.step("web: the page shows the calculator", critical=True):
        page = s.browser().open(PAGE, 1100, 760)
        page.wait("the display shows 0 and the keypad is drawn",
                  "document.querySelector('#display')?.textContent === '0' && document.querySelectorAll('#keypad button').length >= 20")
        # the desktop UI's title bar as the page's top bar, in its order
        # (the GUI signed off, 2026-11-16), at its right end; icons where
        # the window has icons, their names its own (2026-11-18)
        page.wait("the top bar: show tape, advanced, 1k sep, Undo, Redo, Settings",
                  "[...document.querySelectorAll('header.bar button')].map(b => b.getAttribute('aria-label') || b.textContent).join('|') === 'show tape|advanced|1k sep|Undo|Redo|Settings'")
        page.wait("icons but for 1k sep", "[...document.querySelectorAll('header.bar button')].map(b => b.querySelector('svg') ? 'i' : 'w').join('') === 'iiwiii'")
        page.wait("the bar's controls at the right", "(() => { const b = document.querySelector('header.bar').getBoundingClientRect();"
                                                     " const r = document.querySelector('#settings').getBoundingClientRect(); return b.right - r.right < 4; })()")
        page.wait("light, the system's dark scheme or not; no Grand total, no sentence in the empty tape",
                  "!document.documentElement.dataset.theme && !document.querySelector('#grand-total') && document.querySelectorAll('#tape li').length === 0")
        page.wait("1k sep on, Undo off", "document.querySelector('#grouping').getAttribute('aria-pressed') === 'true' && document.querySelector('#undo').disabled")
        page.shot("main")
    with s.step("GUI: the window opens at the basic calculator's size", critical=True):
        gui = s.gui("gui", "office-calculator-gui", home=me)
        sway_frame(s, gui, "mapped (settled)")
        # the window maps with its own frame and keeps it: focused, it is
        # the size it mapped at (goframework R266, desktop-ui-platform-wayland
        # bf8eed5: under sway it mapped frameless and grew by the toolkit's
        # frame a moment later, 337x517 -> 347x524)
        gui.focus()
        time.sleep(1.5)
        sway_frame(s, gui, "focused")
        s.check(gui.size() == gui.first, "the size it mapped at, focused (one frame from the map, R266)", f"{gui.first} -> {gui.size()}")
        w, h = gui.first
        s.check(w < 760 and h < 700, "the basic calculator is snug", f"{w}x{h}")
        gui.dump("main")
        gui.shot("main")
    with s.step("TUI: opens in a terminal and connects"):
        tui = s.terminal("tui", ["office-calculator-tui"], home=me)
        page.wait("three UIs", "document.querySelector('#status')?.textContent.includes('3 UIs')", timeout=15)
        tui.shot("main")

    with s.step("GUI: keys typed show the result as it is typed, Enter finishes it"):
        gui.type("12*(3+4")
        page.wait("84 while typing", "document.querySelector('#display')?.textContent === '84'")
        gui.key("Return")
        page.wait("the expression closed", "document.querySelector('#expression')?.textContent === '12 × (3 + 4) ='")
        gui.shot("typed")
    with s.step("TUI: keys typed in the terminal reach the same calculator"):
        if tui is None:
            raise AssertionError("no terminal UI (an earlier step failed)")
        tui.type("7*6")
        tui.key("Return")
        page.wait("42", "document.querySelector('#expression')?.textContent === '7 × 6 =' && document.querySelector('#display')?.textContent === '42'")
        tui.shot("typed")
    with s.step("web: keys typed in the page; percent as a desk calculator has it"):
        page.type("100+10%")
        page.key("Enter")
        page.wait("110", "document.querySelector('#display')?.textContent === '110'")
        page.wait("three lines on the tape (hidden)", "document.querySelectorAll('#tape li').length === 3")
        page.shot("typed")
    with s.step("GUI: the display shows what the web typed (a screen reader reads it)"):
        s.wait("110 in the window", lambda: any("110" in t for t in gui.texts()), timeout=8,
               seen=lambda: [t for t in gui.texts() if any(c.isdigit() for c in t)][:12])
    with s.step("GUI: Undo takes back the last =, Redo makes it again"):
        gui.press("Undo")
        page.wait("not finished", "!document.querySelector('#expression')?.textContent.endsWith('=')")
        gui.press("Redo")
        page.wait("finished again", "document.querySelector('#expression')?.textContent === '100 + 10% ='")

    # sway gives a floating window the toolkit's frame only at the first
    # size the window asks for after it maps (goframework R266), and the
    # window is fitted again 2 pixels wider for the border: the tape shown
    # and hidden once first, the size the steps below come back to is the
    # one it has then
    if gui is not None:
        # no tape shown and hidden first to settle the size: it is the one
        # the window mapped at (R266)
        s.check(gui.size() == gui.first, "the size the later steps come back to is the mapped one", f"{gui.first} -> {gui.size()}")
    with s.step("GUI: show tape widens the window within the screen, the height and the top left kept"):
        origin = tuple(gui.window()["frame"][:2])
        gui.press("show tape")
        time.sleep(0.3)
        sway_frame(s, gui, "first toggle +0.3 s")
        try:
            # 10 s: a frame held for a frame callback sway withholds from a
            # window under another one no longer waits for the next event
            # (goframework R357, desktop-ui-platform-wayland 5f8ee0c)
            s.wait("wider", lambda: gui.size()[0] > gui.first[0] + 100, timeout=10,
                   seen=lambda: {"size": gui.size(), "first": gui.first, "button": [n["states"] for n in gui.find("show tape")]})
        finally:
            sway_frame(s, gui, "first toggle, done waiting")
            frame_record(s, "sway", "the GUI's log", lines=decoration_lines(gui.program))
        s.check(not decoration_lines(gui.program), "no decoration warning in the GUI's log (R266: it had \"asked client decorations, got server\")", decoration_lines(gui.program))
        s.check(gui.size()[1] == gui.first[1], "the height kept", f"{gui.first} -> {gui.size()}")
        s.check(tuple(gui.window()["frame"][:2]) == origin, "the top left kept (it grows to the right)", f"{origin} -> {gui.window()['frame'][:2]}")
        page.wait("the page's toggle follows", "document.querySelector('#show-tape')?.getAttribute('aria-pressed') === 'true'")
        gui.shot("tape", may_grow=True)
    with s.step("GUI: hiding the tape gives the first size back, the top left kept"):
        gui.press("show tape")
        s.wait("the first size", lambda: gui.size() == gui.first, seen=gui.size)
        s.check(tuple(gui.window()["frame"][:2]) == origin, "the top left kept", f"{origin} -> {gui.window()['frame'][:2]}")
        gui.shot("tape-hidden")
    with s.step("GUI: advanced shows the tabs at the foot, the window grows within the screen, the top left kept"):
        gui.press("advanced")
        s.wait("taller", lambda: gui.size()[1] > gui.first[1])
        s.wait("the tabs in the window", lambda: gui.find("Office", exact=False), timeout=5)
        s.check(tuple(gui.window()["frame"][:2]) == origin, "the top left kept (it grows down)", f"{origin} -> {gui.window()['frame'][:2]}")
        tabs, equals = gui.find("Tabs"), gui.find("Work it out")
        s.check(tabs and equals and tabs[0]["box"][1] > equals[0]["box"][1], "the tabs under the keys",
                f"tabs {tabs[0]['box'] if tabs else None}, = {equals[0]['box'] if equals else None}")
        page.wait("the page's tabs", "!document.querySelector('#tabs').hidden && document.querySelectorAll('#tabs button').length === 9")
        page.wait("the page's tabs at the foot, under the keys and the tax rate",
                  "(() => { const t = document.querySelector('#tabs').getBoundingClientRect(), k = document.querySelector('#keypad').getBoundingClientRect(),"
                  " x = document.querySelector('#tax-rate'); return !x.hidden && x.textContent.includes('Office tax %') && t.top > k.bottom && t.top > x.getBoundingClientRect().bottom; })()")
        gui.shot("advanced", may_grow=True)
    with s.step("GUI: advanced and the tape together still fit the screen"):
        gui.press("show tape")
        s.wait("wider", lambda: gui.size()[0] > gui.first[0] + 100)
        gui.shot("advanced-tape", may_grow=True)
    with s.step("GUI: each tab, advanced with the tape, fits the screen"):
        too_big = []
        for number in range(2, 10):
            gui.key(str(number), mods=["alt"])
            page.wait(f"tab {number}", f"document.querySelectorAll('#tabs button')[{number - 1}]?.getAttribute('aria-selected') === 'true'")
            try:
                gui.shot(f"tab-{number}", may_grow=True)
            except AssertionError as error:
                too_big.append(str(error))
        gui.key("1", mods=["alt"])
        page.wait("Simple again", "document.querySelectorAll('#tabs button')[0]?.getAttribute('aria-selected') === 'true'")
        s.check(not too_big, "; ".join(too_big))
    with s.step("GUI: basic again, the first size"):
        gui.press("show tape")
        gui.press("advanced")
        s.wait("the first size", lambda: gui.size() == gui.first, seen=gui.size)
        page.wait("the page basic", "document.querySelector('#tabs').hidden")
        gui.shot("basic-again")
    with s.step("GUI: 1k sep (thousands separators) off and on"):
        page.key("Escape")
        page.type("1234567")
        page.wait("grouped", "document.querySelector('#display')?.textContent === '1,234,567'")
        def on():
            found = gui.find("1k sep")
            return bool(found) and ("checked" in found[0]["states"] or "pressed" in found[0]["states"])
        s.check(on(), "1k sep on at first, a toggle said to be on (a tool button, goframework R225)", gui.find("1k sep"))
        gui.press("1k sep")
        page.wait("not grouped", "document.querySelector('#display')?.textContent === '1234567'")
        s.wait("1k sep said to be off", lambda: not on(), timeout=5, seen=lambda: gui.find("1k sep"))
        gui.shot("no-separators")
        gui.press("1k sep")
        page.wait("grouped again", "document.querySelector('#display')?.textContent === '1,234,567'")
        s.wait("1k sep said to be on again", on, timeout=5, seen=lambda: gui.find("1k sep"))
        gui.shot("separators-again")
    with s.step("web: the page's 1k sep, Undo and Redo"):
        page.press("#grouping")
        page.wait("not grouped", "document.querySelector('#display')?.textContent === '1234567' && document.querySelector('#grouping').getAttribute('aria-pressed') === 'false'")
        page.shot("no-separators")
        page.press("#undo")
        page.wait("grouped again by Undo", "document.querySelector('#display')?.textContent === '1,234,567' && !document.querySelector('#redo').disabled")
        page.press("#redo")
        page.wait("not grouped again by Redo", "document.querySelector('#display')?.textContent === '1234567' && document.querySelector('#redo').disabled")
        page.press("#grouping")
        page.wait("grouped", "document.querySelector('#display')?.textContent === '1,234,567'")
    with s.step("web: the page's advanced shows the tabs at the foot and Office's tax rate; the terminal shows them too"):
        page.press("#advanced")
        page.wait("nine tabs at the foot", "!document.querySelector('#tabs').hidden && document.querySelector('#tabs').getBoundingClientRect().top > document.querySelector('#keypad').getBoundingClientRect().bottom")
        page.eval("(() => { const t = document.querySelector('#tax'); t.focus(); t.select(); return true; })()")
        page.type("18")
        page.key("Enter")
        if tui is not None:
            s.wait("the terminal's tabs at the foot, the rate set in the page, the keypad's last row in sight",
                   lambda: "Office tax % 18" in tui.screen_text() and " Office   TAX" in tui.screen_text() and "±" in tui.screen_text(), timeout=8,
                   seen=lambda: tui.screen_text()[-600:])
            tui.shot("advanced")
        page.shot("advanced")
        page.press("#advanced")
        page.wait("basic again", "document.querySelector('#tabs').hidden && document.querySelector('#tax-rate').hidden")
        s.wait("the GUI back at its first size", lambda: gui.size() == gui.first, seen=gui.size)
    with s.step("GUI: Settings opens a window of its own within the screen"):
        gui.press("Settings")
        s.wait("a second window", lambda: len(gui.windows()) == 2)
        gui.dump("settings")
        gui.shot("settings", window="all")
        # the dialog's caption is its owner's frame, close alone (goframework
        # R370, R375); the shared theme's button whole on a line of its own
        # (R374: it was squeezed beside the theme filter, its words cut)
        nodes = gui.tree()
        at = [n["path"][0] for n in nodes if len(n["path"]) == 1 and n["name"] == "office-calculator settings"]
        s.check(at, "the Settings window on the accessibility bus", [n["name"] for n in nodes if len(n["path"]) == 1])
        if at:
            mine = [n for n in nodes if n["path"][0] == at[0]]
            caption = [n["name"] for n in mine if n["role"] == "push button" or n["role"] == "button"]
            s.check(not [c for c in caption if c in ("Maximize", "Minimize", "Restore")], "close alone in the dialog's caption (R375)", caption)
            shared = [n for n in mine if n["name"].startswith("Use the shared theme")]
            show = [n for n in mine if n["role"] == "combo box" and n["name"] == "Show"]
            pane = [n for n in mine if len(n["path"]) == 2 and n["role"] == "panel"]
            if shared and show and pane:
                b, f, p = shared[0]["box"], show[0]["box"], pane[0]["box"]
                s.check(b[1] >= f[1] + f[3] and b[0] + b[2] <= p[0] + p[2],
                        "the shared theme's button on its own line, within the page (R374)", f"button {b}, filter {f}, page {p}")
            else:
                s.check(False, "the shared theme's button, the filter and the page found", [(n["role"], n["name"][:30]) for n in mine][:30])
    with s.step("GUI: Settings › Appearance picks a theme, kept in the calculator's own file"):
        theme = me.folder / ".config" / "office-calculator" / "office-calculator-gui-theme.json"
        s.check(not theme.exists(), "no theme file before a pick")
        picked = gui.find("Adwaita", exact=False)
        s.check(picked, "a theme named Adwaita in the list", [t for t in gui.texts()][:40])
        gui.press(picked[0]["name"])
        s.wait("the theme file written", theme.exists, timeout=8)
        gui.shot("settings-picked", window="all")
    with s.step("GUI: closing Settings leaves the calculator"):
        main_title = gui.windows()[0]["caption"]
        for w in gui.windows()[1:]:
            s.session.msg(f"[con_id={w['id']}] kill")
        s.wait("one window", lambda: len(gui.windows()) == 1)
        s.check(gui.windows()[0]["caption"] == main_title, "the calculator's window stays", gui.windows()[0]["caption"])
        # Adwaita, picked above, is larger than the default Office XP
        # (goframework's officexp, since 2026-11-16): the window grows to
        # fit the calculator in it, as it should.
        gui.shot("after-settings", may_grow=True)

    luma = ("(() => { const c = getComputedStyle(document.body).backgroundColor.match(/[0-9.]+/g).map(Number);"
            " return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; })()")
    with s.step("web: Light whatever the system's scheme; Settings › Appearance offers Light and Dark, Dark kept in the browser"):
        page.dark(True)
        time.sleep(0.3)
        s.check(page.eval(luma) > 160, "light under a dark system scheme (the page's own theme, Light by default)", page.eval(luma))
        page.press("#settings")
        page.wait("Settings open, Light and Dark alone, Light picked",
                  "document.querySelector('#settings-dialog').open && [...document.querySelectorAll('#settings-dialog input[name=theme]')].map(r => r.value + (r.checked ? '*' : '')).join('|') === 'light*|dark'")
        page.shot("settings")
        page.press("#settings-dialog input[value=dark]")
        page.wait("a dark background", luma + " < 80")
        page.press("#settings-close")
        page.wait("Settings closed", "!document.querySelector('#settings-dialog').open")
        page.shot("dark")
        try:
            page.eval("setTimeout(() => location.reload(), 50), true")
        except Exception:
            pass
        time.sleep(1.5)
        page.wait("still dark after a reload", "document.querySelector('#display')?.textContent !== undefined && " + luma + " < 80")
        page.press("#settings")
        page.press("#settings-dialog input[value=light]")
        page.press("#settings-close")
        page.wait("light again", luma + " > 160")
        page.dark(False)
    with s.step("TUI: Ctrl+C copies the value, as the window's (it quit before)"):
        tui.key("c", mods=["ctrl"])
        s.wait("the copy's notice", lambda: "Copied" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[-400:])
        s.check(tui.alive() and tui.windows(), "the terminal UI goes on")
        tui.shot("copied")
    with s.step("TUI: the top line's × (Shift+Tab from the keys, Space) ends it, the others go on"):
        tui.key("Escape")
        tui.key("Tab", mods=["shift"])
        tui.key("space")
        s.wait("the terminal UI ended", lambda: not tui.alive() or not tui.windows(), timeout=10)
        page.wait("two UIs", "document.querySelector('#status')?.textContent.includes('2 UIs')")
    with s.step("TUI: Alt+X ends it (every TUI's quit, the owner 2026-11-18), the others go on"):
        tui = s.terminal("tui-altx", ["office-calculator-tui"], home=me)
        page.wait("three UIs again", "document.querySelector('#status')?.textContent.includes('3 UIs')", timeout=15)
        tui.key("x", mods=["alt"])
        s.wait("the terminal UI ended", lambda: not tui.alive() or not tui.windows(), timeout=10)
        page.wait("two UIs", "document.querySelector('#status')?.textContent.includes('2 UIs')")
    with s.step("GUI: the advanced tabs under the keys, turned over, in Breeze light (R263; Office XP's in the advanced shot)"):
        gui.press("Settings")
        s.wait("a second window", lambda: len(gui.windows()) == 2)
        picked = gui.find("Breeze (Plasma 6), 2024, Light")
        s.check(picked, "Breeze (Plasma 6) light in the list", [t for t in gui.texts()][:40])
        gui.press(picked[0]["name"])
        s.wait("Breeze kept", lambda: "breeze6" in theme.read_text(), timeout=8, seen=lambda: theme.read_text())
        for w in gui.windows()[1:]:
            s.session.msg(f"[con_id={w['id']}] kill")
        s.wait("one window", lambda: len(gui.windows()) == 1)
        gui.press("advanced")
        page.wait("advanced", "!document.querySelector('#tabs').hidden")
        tabs, equals = gui.find("Tabs"), gui.find("Work it out")
        s.check(tabs and equals and tabs[0]["box"][1] > equals[0]["box"][1], "the tabs under the keys",
                f"tabs {tabs[0]['box'] if tabs else None}, = {equals[0]['box'] if equals else None}")
        gui.shot("advanced-breeze", may_grow=True)
        gui.press("advanced")
        page.wait("basic again", "document.querySelector('#tabs').hidden")
    with s.step("GUI: closing the window ends it, the daemon serves on"):
        s.session.msg(f"[pid={gui.pid}] kill")
        s.wait("the GUI ended", lambda: not gui.alive(), timeout=10)
        page.wait("one UI", "!document.querySelector('#status')?.textContent.includes('UIs')")
        page.key("Escape")
        page.type("2+2")
        page.wait("4", "document.querySelector('#display')?.textContent === '4'")
    with s.step("R266: the frame under KWin (Wayland, X11) when the window maps and after its first toggle, logged for the framework"):
        kwin_frames(s, page)
    with s.step("web: no console error or uncaught exception all along"):
        page.check_errors()


def kwin_frames(s, page):
    """A nested KWin in desk (desktop-e2e-rig's, Breeze's frame as on
    Plasma): the GUI on its Wayland and on its X11 in turn, a fresh home's
    (the default look), joined to this run's daemon; its window as KWin
    tells it when it maps, settled, after the page turns the tape on (the
    first toggle) and off."""
    kwin = s.rig.KWin(Path(tempfile.mkdtemp(prefix="gfk-", dir="/tmp")))
    seen = 0
    try:
        for backend in ("wayland", "x11"):
            home = s.home(f"kwin-{backend}")
            env = {"WAYLAND_DISPLAY": str(kwin.runtime / kwin.wayland), "DISPLAY": kwin.x11, "XDG_CURRENT_DESKTOP": "KDE",
                   "GOFRAMEWORK_DESKTOP_UI_BACKEND": backend, "GOFRAMEWORK_DESKTOP_UI_TRAY": "off", "GOFRAMEWORK_DESKTOP_UI_ANIMATIONS": "0"}
            if kwin.xauthority:
                env["XAUTHORITY"] = kwin.xauthority
            program = s.program(f"gui-kwin-{backend}", "office-calculator-gui", home=home, env=env)
            try:
                w = kwin.window(pid=program.proc.pid, wait=20)
                where = f"kwin/{backend}"
                if w is None:
                    frame_record(s, where, "no window", lines=decoration_lines(program))
                    continue
                seen += 1
                frame_record(s, where, "mapped", frame=w["frame"], client=w["client"], active=w["active"])
                at_map = w["frame"]
                time.sleep(1.5)
                w = kwin.window(pid=program.proc.pid) or w
                frame_record(s, where, "settled", frame=w["frame"], client=w["client"], active=w["active"])
                mapped = w["frame"]
                s.check(mapped[2:] == at_map[2:], f"{where}: settled at the size it mapped at (R266)", f"{at_map} -> {mapped}")
                before = w["frame"]
                for state in ("on", "off"):
                    page.click("#show-tape")
                    deadline = time.time() + 10
                    while time.time() < deadline:
                        w = kwin.window(pid=program.proc.pid) or w
                        if w["frame"] != before:
                            break
                        time.sleep(0.3)
                    time.sleep(0.5)
                    w = kwin.window(pid=program.proc.pid) or w
                    frame_record(s, where, f"after the tape {state} (toggle {1 if state == 'on' else 2})", frame=w["frame"], client=w["client"])
                    before = w["frame"]
                frame_record(s, where, "the GUI's log", lines=decoration_lines(program))
                s.check(w["frame"][2:] == mapped[2:], f"{where}: the tape off gives the mapped size back, one frame throughout (R266)", f"{mapped} -> {w['frame']}")
                s.check(not decoration_lines(program), f"{where}: no decoration warning in the GUI's log", decoration_lines(program))
            finally:
                program.stop()
    finally:
        kwin.stop()
    s.check(seen > 0, "KWin showed the GUI's window (the log in r266-frames.jsonl)")

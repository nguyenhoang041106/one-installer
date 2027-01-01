"""Starts one tool of the Second Brain without a black window. If the tool stops with a problem, a message says what it was."""
import io
import os
import runpy
import sys
import traceback

sys.dont_write_bytecode = True


def show(name, text):
    try:
        import tkinter
        from tkinter import messagebox
        window = tkinter.Tk()
        window.withdraw()
        window.attributes("-topmost", True)
        messagebox.showinfo(name, text, parent=window)
        window.destroy()
    except Exception:
        if sys.__stderr__:
            print(text, file=sys.__stderr__)


def main(script):
    script = os.path.abspath(script)
    name = os.path.basename(os.path.dirname(script))
    said = io.StringIO()
    if sys.stdout is None:
        sys.stdout = said
    if sys.stderr is None:
        sys.stderr = said
    if not os.path.isfile(script):
        show(name, f"This file is not there any more:\n{script}\n\nStart the installer again to bring it back.")
        return
    sys.argv = [script]
    sys.path[0] = os.path.dirname(script)
    os.chdir(os.path.dirname(script))
    code = 0
    try:
        runpy.run_path(script, run_name="__main__")
    except SystemExit as end:
        code = end.code
        if isinstance(code, str):
            said.write(code)
    except BaseException:
        code = 1
        said.write(traceback.format_exc())
    if code:
        show(name, said.getvalue().strip()[-1500:] or f"{name} stopped with a problem and did not say which.")


if __name__ == "__main__" and len(sys.argv) > 1:
    main(sys.argv[1])

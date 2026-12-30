# Runs a Python block: a JSON request on stdin, a JSON answer on stdout. What
# the block prints goes to stderr, so it cannot be taken for the answer.
import base64, json, os, resource, sys, traceback, types

# System libraries of VNVR may hold a connection open just as this starts, and
# it would come along.
os.closerange(3, min(resource.getrlimit(resource.RLIMIT_NOFILE)[0], 1 << 16))
for what, most in ((resource.RLIMIT_FSIZE, 200 << 20), (resource.RLIMIT_NOFILE, 256), (resource.RLIMIT_CORE, 0)):
    resource.setrlimit(what, (most, most))
q = json.loads(sys.stdin.buffer.read())
out = os.fdopen(os.dup(1), "wb")
os.dup2(2, 1)
# First, as for a script in its own folder.
sys.path[:0] = q["project"]
sys.path += [q["env"], os.getcwd()]


def script(path, *args):
    """Runs a file of the project as from a command line. Gives what it
    printed: a value when that is JSON, else the text."""
    import contextlib, io, runpy
    if not q["project"]:
        raise FileNotFoundError("this block has no project")
    at, raw = os.path.join(q["project"][0], path), io.BytesIO()
    out = io.TextIOWrapper(raw, "utf-8", write_through=True)
    text = ""
    sys.argv = [at, *map(str, args)]
    sys.path.insert(0, os.path.dirname(at))
    try:
        with contextlib.redirect_stdout(out):
            runpy.run_path(at, run_name="__main__")
    except SystemExit as e:
        if e.code not in (None, 0):
            raise RuntimeError(f"{path} stopped: {e.code}") from None
    finally:
        text = raw.getvalue().decode("utf-8", "replace")
        print(text, end="")
    try:
        return json.loads(text)
    except ValueError:
        return text.strip()


sys.modules["vnvr"] = types.ModuleType("vnvr")
sys.modules["vnvr"].script = script
data = q["data"]
if q.get("picture"):
    data["picture"] = base64.b64decode(q["picture"])
try:
    block = {"__name__": "block"}
    exec(compile(q["code"], "block.py", "exec"), block)
    if not callable(block.get("run")):
        raise NameError("def run(data) is missing")
    answer = {"result": block["run"](data)}
    text = json.dumps(answer, ensure_ascii=False, default=str)
except BaseException as e:
    line = 0
    if isinstance(e, SyntaxError) and e.filename == "block.py":
        line = e.lineno or 0
    for f in traceback.extract_tb(e.__traceback__):
        if f.filename == "block.py":
            line = f.lineno
    traceback.print_exc()
    text = json.dumps({"error": f"{type(e).__name__}: {getattr(e, 'msg', None) or e}"[:500], "line": line})
sys.stdout.flush()
sys.stderr.flush()
out.write(text.encode("utf-8", "replace"))
out.flush()
os._exit(0)

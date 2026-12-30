# Runs a Python block: a JSON request on stdin, a JSON answer on stdout. What
# the block prints goes to stderr, so it cannot be taken for the answer.
import base64, json, os, resource, sys, traceback

for what, most in ((resource.RLIMIT_FSIZE, 200 << 20), (resource.RLIMIT_NOFILE, 256), (resource.RLIMIT_CORE, 0)):
    resource.setrlimit(what, (most, most))
q = json.loads(sys.stdin.buffer.read())
out = os.fdopen(os.dup(1), "wb")
os.dup2(2, 1)
sys.path += [q["env"], os.getcwd()]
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

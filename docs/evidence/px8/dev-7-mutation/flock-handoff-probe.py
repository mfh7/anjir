import faulthandler, os, sys, threading, time
faulthandler.dump_traceback_later(20, exit=True)
ROOT="/private/tmp/claude-501/-Users-user-VSCode-anjir/e54c4a37-dd77-427f-94b1-caec2efafaaf/scratchpad/dev-px8-7"
sys.path.insert(0, ROOT); sys.path.insert(0, ROOT+"/tests")
import anjirlib.core.seat_runner as r
endpoint = os.path.join(os.environ["TMPDIR"], "fl2", "sock")
T0 = time.time()
def say(*a):
    print(round(time.time()-T0,2), *a, flush=True)
def body(tag, stop):
    say(tag, "enter")
    try:
        r.serve(endpoint, lambda c: None, stop)
    except BaseException as e:
        say(tag, "raised", repr(e))
    finally:
        say(tag, "exit")
s1, s2 = threading.Event(), threading.Event()
t1 = threading.Thread(target=body, args=("first", s1), daemon=True); t1.start()
while not os.path.exists(r.runner_record_path(endpoint)): time.sleep(0.02)
say("first ready")
t2 = threading.Thread(target=body, args=("second", s2), daemon=True); t2.start()
t2.join(1.5); say("second alive after 1.5s:", t2.is_alive())
s1.set(); say("first stop set")
t1.join(20); say("first joined, alive:", t1.is_alive())
t2.join(20); say("second joined, alive:", t2.is_alive())
s2.set(); t2.join(5)
say("done")

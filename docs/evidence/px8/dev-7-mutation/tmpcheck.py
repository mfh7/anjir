import os, sys, time
start = float(sys.argv[1])
def birth(p):
    st = os.lstat(p)
    return getattr(st, "st_birthtime", st.st_mtime)
for root in ("/private/tmp", "/private/tmp/anjir", "/private/tmp/anjir-ctl"):
    if not os.path.isdir(root):
        print(f"{root}: absent")
        continue
    names = sorted(os.listdir(root))
    new = [n for n in names if birth(os.path.join(root, n)) >= start]
    print(f"{root}: {len(names)} entries; new since run start: {new}")

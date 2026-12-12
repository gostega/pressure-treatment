import json, os, sys, urllib.request
board = urllib.request.urlopen(sys.argv[1] + "/api/board").read().decode()
with open("/proc/self/net/dev") as f:
    names = [line.split(":")[0].strip() for line in f.readlines()[2:]]
with open(os.path.join(sys.argv[2], "isolated.json"), "w") as f:
    json.dump({"interfaces": names}, f)
print(json.dumps({"stages": {"has_board": {"reached": True, "evidence": board.strip()}}}))

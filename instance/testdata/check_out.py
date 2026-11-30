import json, os, sys, urllib.request
board = urllib.request.urlopen(sys.argv[1] + "/api/board").read().decode()
with open(os.path.join(sys.argv[2], "seen.json"), "w") as f:
    json.dump({"argv_url": sys.argv[1], "env_url": os.environ.get("PT_INSTANCE_URL"), "board": board}, f)
print(json.dumps({"stages": {"has_board": {"reached": True, "evidence": board.strip()}}}))

import json, sys, urllib.request
board = urllib.request.urlopen(sys.argv[1] + "/api/board").read().decode()
print(json.dumps({"stages": {
    "has_board": {"reached": "paths" in board, "evidence": "board: " + board.strip()},
    "has_wal": {"reached": "recent" in board, "evidence": "wal read"},
}}))

"""Export committed task rows, including rows saved before cancellation."""
import json
from pathlib import Path
import sqlite3
import sys
platform, path = sys.argv[1:3]
directory = Path(path)
tables = {"dy":["douyin_aweme","douyin_aweme_comment"],"xhs":["xhs_note","xhs_note_comment"],"bili":["bilibili_video","bilibili_video_comment"],"ks":["kuaishou_video","kuaishou_video_comment"],"wb":["weibo_note","weibo_note_comment"],"tieba":["tieba_note","tieba_comment"],"zhihu":["zhihu_content","zhihu_comment"]}
items = []
path = directory / "results.sqlite"
if path.exists():
    with sqlite3.connect(f"file:{path}?mode=ro", uri=True) as connection:
        connection.row_factory = sqlite3.Row
        existing = {row[0] for row in connection.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        for table in tables[platform]:
            if table in existing:
                items.extend({"kind":table,"payload":dict(row)} for row in connection.execute('SELECT * FROM "'+table+'"'))
        if platform == "dy" and "proxy_product_observations" in existing:
            items.extend({"kind":"douyin_products", "payload":json.loads(row[0])} for row in connection.execute("SELECT payload FROM proxy_product_observations ORDER BY aweme_id"))
(directory / "results.json").write_text(json.dumps(items,ensure_ascii=False),encoding="utf-8")

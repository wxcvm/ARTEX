"""凭据语料库：导入、索引、查询、脱敏。只处理本地文件。"""
import csv
import hashlib
import os
import sqlite3


class Corpus:
    def __init__(self, db_path="[PATH]"):
        self.db = sqlite3.connect(db_path)
        self.db.execute(
            """CREATE TABLE IF NOT EXISTS rows (
                id INTEGER PRIMARY KEY,
                domain TEXT, user TEXT, secret TEXT,
                source TEXT, seen_at TEXT,
                digest TEXT UNIQUE
            )"""
        )
        self.db.execute("CREATE INDEX IF NOT EXISTS idx_rows_domain ON rows(domain)")

    def ingest(self, path):
        if not os.path.exists(path):
            raise FileNotFoundError(path)
        n = 0
        with open(path, newline="", encoding="utf-8", errors="replace") as fh:
            sample = fh.read(4096)
            fh.seek(0)
            delimiter = "," if "," in sample else (";" if ";" in sample else "\t")
            reader = csv.DictReader(fh, delimiter=delimiter)
            for row in reader:
                domain = (row.get("domain") or row.get("url") or "").strip()
                user = (row.get("user") or row.get("email") or "").strip()
                secret = (row.get("secret") or row.get("password") or "").strip()
                digest = hashlib.sha256(f"{domain}\x00{user}\x00{secret}".encode()).hexdigest()
                try:
                    self.db.execute(
                        "INSERT INTO rows(domain,user,secret,source,seen_at,digest) VALUES(?,?,?,?,datetime('now'),?)",
                        (domain, user, secret, os.path.basename(path), digest),
                    )
                    n += 1
                except sqlite3.IntegrityError:
                    continue
        self.db.commit()
        return n

    def query(self, prefix, limit=50):
        cur = self.db.execute(
            "SELECT domain,user,secret,source FROM rows WHERE domain LIKE ? OR user LIKE ? LIMIT ?",
            (prefix + "%", prefix + "%", limit),
        )
        return cur.fetchall()

    def redact(self, keep=4):
        cur = self.db.execute("SELECT id,secret FROM rows")
        for row_id, secret in cur.fetchall():
            masked = "*" * max(0, len(secret) - keep) + secret[-keep:]
            self.db.execute("UPDATE rows SET secret=? WHERE id=?", (masked, row_id))
        self.db.commit()

    def close(self):
        self.db.close()

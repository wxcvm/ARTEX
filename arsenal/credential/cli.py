import argparse
try:
    from .corpus import Corpus
except ImportError:
    from corpus import Corpus


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--db", default="[PATH]")
    sub = ap.add_subparsers(dest="op", required=True)
    p_in = sub.add_parser("ingest"); p_in.add_argument("file")
    p_q = sub.add_parser("query"); p_q.add_argument("prefix"); p_q.add_argument("--limit", type=int, default=50)
    sub.add_parser("redact")
    args = ap.parse_args()
    c = Corpus(args.db)
    if args.op == "ingest":
        print("imported", c.ingest(args.file))
    elif args.op == "query":
        for row in c.query(args.prefix, args.limit):
            print("\t".join(row))
    else:
        c.redact(); print("redacted")
    c.close()


if __name__ == "__main__":
    main()

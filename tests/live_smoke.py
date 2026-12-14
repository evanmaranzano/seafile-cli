#!/usr/bin/env python3
"""Live smoke test for seafile-cli against a Seafile server.

Standard library only. Read-only when --skip-write is given; otherwise it also
runs write tests confined to /_seafile-cli-selftest_<unix_ts>/ in the target library.

The server URL must be supplied with --server or SEAFILE_SERVER, and the target
library with --repo. There are no built-in defaults.

Security:
- The auth token comes from SEAFILE_TOKEN, else the legacy
  %USERPROFILE%\\.seafile-skill\\config.json ("token" field).
- The token is passed to child processes only through the environment; it is
  never part of a command line and never echoed in any output.

Assumptions about the CLI (see docs/CONTRACT.md for the command table):
- Global flags (--server, --json) are accepted before the domain name.
- Command flags (--dir, --yes, --repo, -o) follow positional arguments.
- Exit 0 = success, 1 = runtime error, 2 = usage error / missing --yes.

Usage:
    python tests/live_smoke.py --server https://seafile.example.com --repo "My Library"
    python tests/live_smoke.py --server https://seafile.example.com --repo "My Library" --skip-write
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time

DEFAULT_CONFIG = os.path.join(
    os.environ.get("USERPROFILE") or os.path.expanduser("~"),
    ".seafile-skill",
    "config.json",
)
EXPECTED_FILE = "example.pdf"
SELFTEST_PREFIX = "_seafile-cli-selftest_"
TOTAL_TIMEOUT = 300.0
CALL_TIMEOUT = 60.0


class SmokeError(Exception):
    """A failed assertion or an unrunnable command."""


def load_token() -> str:
    """Return the auth token without ever echoing it."""
    token = os.environ.get("SEAFILE_TOKEN", "").strip()
    if token:
        return token
    path = DEFAULT_CONFIG
    try:
        with open(path, "r", encoding="utf-8") as fh:
            data = json.load(fh)
    except FileNotFoundError:
        raise SmokeError("no token: set SEAFILE_TOKEN or create " + path)
    except (OSError, ValueError) as exc:
        raise SmokeError("cannot read token config " + path + ": " + type(exc).__name__)
    token = data.get("token") if isinstance(data, dict) else None
    if not isinstance(token, str) or not token.strip():
        raise SmokeError("no token field in " + path)
    return token.strip()


def as_items(value):
    """Return a JSON array, accepting object wrappers such as {"items": [...]}."""
    if isinstance(value, list):
        return value
    if isinstance(value, dict):
        for key in ("items", "data", "results", "files", "links", "entries",
                    "repos", "dirents", "history"):
            if isinstance(value.get(key), list):
                return value[key]
    raise SmokeError("expected a JSON array, got " + type(value).__name__)


def is_number(value) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def sha256_file(path: str) -> str:
    digest = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


class Smoke:
    def __init__(self, args, token: str):
        self.bin = os.path.abspath(args.bin)
        self.server = args.server
        self.repo = args.repo
        self.read_repo = args.read_repo
        self.read_dir = args.read_dir.rstrip("/") or "/"
        self.read_file = args.read_file
        self.search_term = args.search_term
        self.skip_write = args.skip_write
        self.token = token
        self.passed = 0
        self.failed = 0
        self.hard_deadline = time.monotonic() + TOTAL_TIMEOUT
        # Leave a 30s budget for cleanup inside the overall 300s.
        self.deadline = self.hard_deadline - 30.0
        self.tmpdir = tempfile.mkdtemp(prefix="seafile-cli-smoke-")
        self.stamp = int(time.time())
        self.dirname = SELFTEST_PREFIX + str(self.stamp)
        self.dirpath = "/" + self.dirname
        self.local_file = os.path.join(self.tmpdir, "selftest-" + str(self.stamp) + ".bin")
        self.download_file = os.path.join(self.tmpdir, "download-" + str(self.stamp) + ".bin")
        self.remote_file = self.dirpath + "/" + os.path.basename(self.local_file)
        self.dir_created = False
        self.starred = False
        self.share_token = None
        self._repo_id = None

    # ---- output and process helpers -------------------------------------

    def invoke(self, args, want_json: bool = True, timeout: float = CALL_TIMEOUT):
        if not os.path.isfile(self.bin):
            raise SmokeError("binary not found")
        remaining = self.deadline - time.monotonic()
        if remaining <= 0:
            raise SmokeError("overall 300s timeout exceeded")
        timeout = min(timeout, remaining)
        argv = [self.bin, "--server", self.server]
        if want_json:
            argv.append("--json")
        argv.extend(args)
        if self.token and any(self.token in part for part in argv):
            raise SmokeError("refusing to put the token on the command line")
        env = os.environ.copy()
        env["SEAFILE_TOKEN"] = self.token
        env["SEAFILE_SERVER"] = self.server
        try:
            return subprocess.run(
                argv,
                env=env,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=timeout,
            )
        except subprocess.TimeoutExpired:
            raise SmokeError("command timed out after %.0fs" % timeout)
        except OSError as exc:
            raise SmokeError("cannot run CLI: " + type(exc).__name__)

    def ok(self, args, want_json: bool = True, timeout: float = CALL_TIMEOUT):
        cp = self.invoke(args, want_json=want_json, timeout=timeout)
        if cp.returncode != 0:
            raise SmokeError("exit %d" % cp.returncode)
        if not want_json:
            return cp.stdout
        try:
            return json.loads(cp.stdout)
        except json.JSONDecodeError:
            raise SmokeError("stdout is not valid JSON")

    def case(self, name: str, fn) -> bool:
        if self.deadline - time.monotonic() <= 0:
            self.failed += 1
            print("FAIL " + name + ": overall 300s timeout exceeded")
            return False
        try:
            fn()
        except SmokeError as exc:
            self.failed += 1
            print("FAIL " + name + ": " + (str(exc) or "error"))
        except Exception as exc:  # noqa: BLE001 - report only the exception type
            self.failed += 1
            print("FAIL " + name + ": " + type(exc).__name__)
        else:
            self.passed += 1
            print("PASS " + name)
            return True
        return False

    # ---- repo pinning ----------------------------------------------------

    def pinned_repo(self) -> str:
        """Pin the target library to one exact match and use its ID for writes."""
        if self._repo_id:
            return self._repo_id
        if len(self.repo) == 36 and all(c in "0123456789abcdefABCDEF-" for c in self.repo):
            self._repo_id = self.repo
            return self._repo_id
        repos = as_items(self.ok(["repo", "list"]))
        exact = [r for r in repos if isinstance(r, dict) and r.get("name") == self.repo]
        if len(exact) != 1:
            raise SmokeError("cannot pin repo %r to exactly one library" % self.repo)
        repo_id = exact[0].get("id")
        if not repo_id:
            raise SmokeError("library %r has no id" % self.repo)
        self._repo_id = str(repo_id)
        return self._repo_id

    # ---- read-only cases -------------------------------------------------

    def read_cases(self) -> None:
        self.case("auth whoami", self.case_whoami)
        self.case("repo list (>=3 libraries)", self.case_repo_list)
        self.case("file list " + self.read_repo + " root", self.case_list_library)
        self.case("file list " + self.read_repo + " " + self.read_dir + " has "
                  + self.read_file, self.case_list_docs)
        self.case("search " + self.search_term, self.case_search)
        self.case("account quota", self.case_quota)
        self.case("trash list", self.case_trash)
        self.case("history list known file", self.case_history)

    def case_whoami(self) -> None:
        value = self.ok(["auth", "whoami"])
        if not isinstance(value, dict):
            raise SmokeError("whoami did not return an object")
        if not (value.get("email") or value.get("name")):
            raise SmokeError("whoami returned neither email nor name")

    def case_repo_list(self) -> None:
        repos = as_items(self.ok(["repo", "list"]))
        if len(repos) < 3:
            raise SmokeError("expected at least 3 libraries, got %d" % len(repos))
        for repo in repos:
            if not isinstance(repo, dict) or not repo.get("name"):
                raise SmokeError("repo entry without a name")

    def case_list_library(self) -> None:
        entries = as_items(self.ok(["file", "list", self.read_repo]))
        for entry in entries:
            if not isinstance(entry, dict) or not entry.get("name"):
                raise SmokeError("dirent without a name")

    def case_list_docs(self) -> None:
        entries = as_items(self.ok(["file", "list", self.read_repo, self.read_dir]))
        names = [str(e.get("name", "")).lower() for e in entries if isinstance(e, dict)]
        if self.read_file.lower() not in names:
            raise SmokeError(self.read_file + " not found in the listing")

    def case_search(self) -> None:
        hits = as_items(self.ok(["search", self.search_term]))
        if not hits:
            raise SmokeError("search returned no hits")
        blob = " ".join(str(h.get("name", "")) + " " + str(h.get("path", ""))
                        for h in hits if isinstance(h, dict)).lower()
        if self.search_term.lower() not in blob:
            raise SmokeError("no hit mentions " + self.search_term)

    def case_quota(self) -> None:
        value = self.ok(["account", "quota"])
        if not isinstance(value, dict):
            raise SmokeError("quota did not return an object")
        if not is_number(value.get("usage")) or not is_number(value.get("total")):
            raise SmokeError("quota lacks numeric usage/total")

    def case_trash(self) -> None:
        as_items(self.ok(["trash", "list", self.pinned_repo()]))

    def case_history(self) -> None:
        path = self.read_dir.rstrip("/") + "/" + self.read_file
        entries = as_items(self.ok(["history", "list", self.read_repo, path]))
        if not entries:
            raise SmokeError("history is empty for a known file")
        first = entries[0]
        if not isinstance(first, dict) or not (first.get("commit_id") or first.get("rev_file_id")):
            raise SmokeError("history entry lacks commit_id/rev_file_id")

    # ---- write cases -----------------------------------------------------

    def write_cases(self) -> None:
        if not self.case("self-test dir absent", self.case_dir_absent):
            print("SKIP remaining write cases: directory precondition failed")
            return
        if not self.case("file mkdir self-test dir", self.case_mkdir):
            print("SKIP remaining write cases: self-test dir was not created")
            return
        self.case("upload 1MB file", self.case_upload)
        self.case("upload duplicate name is renamed", self.case_upload_duplicate)
        self.case("file stat uploaded file", self.case_stat)
        self.case("download round-trip SHA256", self.case_download)
        self.case("download refuses existing target", self.case_download_refuses)
        self.case("share create/list/open/rm", self.case_share)
        self.case("star add/list/rm", self.case_star)
        self.case("search self-test file", self.case_search_selftest)
        self.case("file rm uploaded file", self.case_file_rm)
        self.case("mkdir + rm --dir", self.case_mkdir_rm)

    def case_dir_absent(self) -> None:
        entries = as_items(self.ok(["file", "list", self.pinned_repo(), "/"]))
        if any(isinstance(e, dict) and e.get("name") == self.dirname for e in entries):
            raise SmokeError("self-test dir already exists: " + self.dirpath)

    def case_mkdir(self) -> None:
        self.ok(["file", "mkdir", self.pinned_repo(), self.dirpath], want_json=False)
        self.dir_created = True

    def make_local_file(self) -> None:
        if os.path.exists(self.local_file):
            return
        with open(self.local_file, "wb") as fh:
            fh.write(os.urandom(1024 * 1024))

    def case_upload(self) -> None:
        self.make_local_file()
        self.ok(
            ["file", "upload", self.local_file, self.pinned_repo(), self.dirpath],
            want_json=False,
        )

    def case_upload_duplicate(self) -> None:
        """A second upload of the same name must report the server-renamed name."""
        name = "dup-%d.bin" % self.stamp
        dir_a = os.path.join(self.tmpdir, "dup-a")
        dir_b = os.path.join(self.tmpdir, "dup-b")
        os.makedirs(dir_a, exist_ok=True)
        os.makedirs(dir_b, exist_ok=True)
        local_a = os.path.join(dir_a, name)
        local_b = os.path.join(dir_b, name)
        with open(local_a, "wb") as fh:
            fh.write(b"A" * 777)
        with open(local_b, "wb") as fh:
            fh.write(b"B" * 888)
        first = self.ok(["file", "upload", local_a, self.pinned_repo(), self.dirpath])
        second = self.ok(["file", "upload", local_b, self.pinned_repo(), self.dirpath])
        if first.get("name") != name or int(first.get("size", 0)) != 777:
            raise SmokeError("first upload metadata is wrong: %r" % (first,))
        renamed = second.get("name")
        if not renamed or renamed == name:
            raise SmokeError("duplicate upload kept the requested name: %r" % (renamed,))
        if not str(second.get("path", "")).endswith("/" + renamed):
            raise SmokeError("duplicate upload path %r does not match name %r"
                             % (second.get("path"), renamed))
        if int(second.get("size", 0)) != 888:
            raise SmokeError("duplicate upload size is wrong: %r" % (second,))
        entries = as_items(self.ok(["file", "list", self.pinned_repo(), self.dirpath]))
        sizes = {e.get("name"): e.get("size") for e in entries if isinstance(e, dict)}
        if sizes.get(name) != 777 or sizes.get(renamed) != 888:
            raise SmokeError("duplicate upload listing sizes are wrong: %r" % (sizes,))
        fetched = os.path.join(self.tmpdir, "renamed-%d.bin" % self.stamp)
        self.ok(["file", "download", self.pinned_repo(), second["path"], "-o", fetched],
                want_json=False)
        if sha256_file(fetched) != sha256_file(local_b):
            raise SmokeError("downloaded renamed file content does not match")

    def case_stat(self) -> None:
        value = self.ok(["file", "stat", self.pinned_repo(), self.remote_file])
        if not isinstance(value, dict):
            raise SmokeError("file stat did not return an object")
        try:
            size = int(value.get("size"))
        except (TypeError, ValueError):
            raise SmokeError("stat returned no numeric size")
        if size != 1024 * 1024:
            raise SmokeError("stat size %d != 1048576" % size)

    def case_download(self) -> None:
        self.make_local_file()
        self.ok(
            ["file", "download", self.pinned_repo(), self.remote_file,
             "-o", self.download_file],
            want_json=False,
        )
        if not os.path.isfile(self.download_file):
            raise SmokeError("download produced no file")
        if sha256_file(self.local_file) != sha256_file(self.download_file):
            raise SmokeError("SHA256 mismatch after download")

    def case_download_refuses(self) -> None:
        target = os.path.join(self.tmpdir, "overwrite-%d.bin" % self.stamp)
        sentinel = b"sentinel-" + str(self.stamp).encode()
        with open(target, "wb") as fh:
            fh.write(sentinel)
        cp = self.invoke(["file", "download", self.pinned_repo(), self.remote_file,
                          "-o", target], want_json=False)
        if cp.returncode != 2:
            raise SmokeError("existing target: exit %d, want 2" % cp.returncode)
        if "--force" not in cp.stderr:
            raise SmokeError("existing target: no --force hint")
        with open(target, "rb") as fh:
            if fh.read() != sentinel:
                raise SmokeError("existing target was modified without --force")
        self.ok(["file", "download", self.pinned_repo(), self.remote_file,
                 "-o", target, "--force"], want_json=False)
        if sha256_file(target) != sha256_file(self.local_file):
            raise SmokeError("--force download did not replace the target")

    def case_share(self) -> None:
        value = self.ok(["share", "create", self.pinned_repo(), self.remote_file])
        if not isinstance(value, dict):
            raise SmokeError("share create did not return an object")
        token = value.get("token")
        if not token:
            raise SmokeError("share create returned no token")
        self.share_token = str(token)
        if not value.get("link"):
            raise SmokeError("share create returned no link")
        links = as_items(self.ok(["share", "list", self.pinned_repo(), self.remote_file]))
        if not any(str(link.get("token")) == self.share_token
                   for link in links if isinstance(link, dict)):
            raise SmokeError("created share link is missing from share list")
        opened = self.ok(["share", "open", self.share_token])
        if not isinstance(opened, dict) or str(opened.get("token")) != self.share_token:
            raise SmokeError("share open did not return the created link")
        self.ok(["share", "rm", self.share_token], want_json=False)
        self.share_token = None

    def case_star(self) -> None:
        repo_id = self.pinned_repo()
        self.ok(["star", "add", repo_id, self.remote_file], want_json=False)
        self.starred = True
        items = as_items(self.ok(["star", "list"]))
        if not any(str(item.get("repo_id")) == repo_id and item.get("path") == self.remote_file
                   for item in items if isinstance(item, dict)):
            raise SmokeError("starred file is missing from star list")
        self.ok(["star", "rm", repo_id, self.remote_file], want_json=False)
        self.starred = False

    def case_search_selftest(self) -> None:
        name = os.path.basename(self.local_file)
        for attempt in range(6):
            hits = as_items(self.ok(["search", name, "--repo", self.pinned_repo()]))
            if any(isinstance(h, dict) and h.get("name") == name for h in hits):
                if any(not isinstance(h, dict) or not h.get("repo_name") for h in hits):
                    raise SmokeError("search --repo hit without repo_name")
                return
            if attempt < 5:
                time.sleep(2)
        raise SmokeError("search index did not return " + name + " within 12s")

    def case_file_rm(self) -> None:
        self.ok(["file", "rm", self.pinned_repo(), self.remote_file, "--yes"], want_json=False)
        entries = as_items(self.ok(["file", "list", self.pinned_repo(), self.dirpath]))
        name = os.path.basename(self.remote_file)
        if any(isinstance(e, dict) and e.get("name") == name for e in entries):
            raise SmokeError("deleted file is still listed")

    def case_mkdir_rm(self) -> None:
        subdir = self.dirpath + "/sub"
        self.ok(["file", "mkdir", self.pinned_repo(), subdir], want_json=False)
        self.ok(
            ["file", "rm", self.pinned_repo(), subdir, "--dir", "--yes"],
            want_json=False,
        )

    # ---- cleanup ---------------------------------------------------------

    def cleanup(self) -> None:
        self.deadline = self.hard_deadline
        repo = None
        try:
            repo = self.pinned_repo()
        except Exception:  # noqa: BLE001 - cleanup is best effort
            self.failed += 1
            print("FAIL cleanup: cannot resolve target library")
        if repo:
            def attempt(args, label: str) -> bool:
                try:
                    cp = self.invoke(args, want_json=False, timeout=30.0)
                except SmokeError as exc:
                    self.failed += 1
                    print("FAIL " + label + ": " + (str(exc) or "error"))
                    return False
                if cp.returncode != 0:
                    self.failed += 1
                    print("FAIL " + label + ": exit %d" % cp.returncode)
                    return False
                return True

            if self.share_token:
                if attempt(["share", "rm", self.share_token], "cleanup share link"):
                    self.share_token = None
            if self.starred:
                if attempt(["star", "rm", repo, self.remote_file], "cleanup star"):
                    self.starred = False
            if self.dir_created:
                if attempt(["file", "rm", repo, self.dirpath, "--dir", "--yes"],
                           "cleanup self-test dir"):
                    print("CLEANUP removed " + self.dirpath
                          + " (left in library trash; no trash clean was run)")
        shutil.rmtree(self.tmpdir, ignore_errors=True)


def parse_args(argv=None):
    parser = argparse.ArgumentParser(description="Live smoke test for seafile-cli.")
    parser.add_argument("--bin", default=os.path.join("dist", "seafile-cli.exe"),
                        help="path to seafile-cli.exe (default: dist/seafile-cli.exe)")
    parser.add_argument("--server", default=None,
                        help="Seafile server URL (required; may also be set with SEAFILE_SERVER)")
    parser.add_argument("--repo", required=True,
                        help="target library for read/write tests")
    parser.add_argument("--read-repo", default="LibraryA",
                        help="library with the read-only fixtures (default: LibraryA)")
    parser.add_argument("--read-dir", default="/docs",
                        help="directory with the read-only fixture file (default: /docs)")
    parser.add_argument("--read-file", default=EXPECTED_FILE,
                        help="file the read-only cases expect (default: " + EXPECTED_FILE + ")")
    parser.add_argument("--search-term", default="seafile",
                        help="keyword for the search case (default: seafile)")
    parser.add_argument("--skip-write", action="store_true",
                        help="run read-only cases only")
    args = parser.parse_args(argv)
    if not args.server:
        args.server = os.environ.get("SEAFILE_SERVER", "").strip()
    if not args.server:
        parser.error("--server or SEAFILE_SERVER is required")
    return args


def main(argv=None) -> int:
    args = parse_args(argv)
    try:
        token = load_token()
    except SmokeError as exc:
        print("FAIL setup: " + str(exc))
        return 1
    smoke = Smoke(args, token)
    print("seafile-cli live smoke test")
    print("  bin:    " + smoke.bin)
    print("  server: " + smoke.server)
    print("  repo:   " + smoke.repo)
    print("  mode:   " + ("read-only (--skip-write)" if smoke.skip_write else "read + write"))
    if not os.path.isfile(smoke.bin):
        shutil.rmtree(smoke.tmpdir, ignore_errors=True)
        print("FAIL setup: binary not found: " + smoke.bin)
        return 1
    if not smoke.skip_write:
        print("NOTE: write cases run under /_seafile-cli-selftest_<ts>/ in " + smoke.repo)
    try:
        smoke.read_cases()
        if not smoke.skip_write:
            smoke.write_cases()
        else:
            print("SKIP write cases (--skip-write)")
    finally:
        if not smoke.skip_write:
            smoke.cleanup()
        else:
            shutil.rmtree(smoke.tmpdir, ignore_errors=True)
    print("SUMMARY: %d passed, %d failed" % (smoke.passed, smoke.failed))
    return 1 if smoke.failed else 0


if __name__ == "__main__":
    sys.exit(main())

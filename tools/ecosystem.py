#!/usr/bin/env python3
"""Plan 7.C: run public modules' own tests against encoding/xml and against the
v1 compatibility layer (github.com/go-xml-experiment/xml/v1) and classify the
difference.

  python3 tools/ecosystem.py WORKDIR REPORT.json NAME=URL[#"packages"] ...

For every module: shallow clone into a temporary directory under WORKDIR,
record the commit, run `go test -json ./...` unmodified (baseline), then rewrite
every import of "encoding/xml" to the v1 package, point go.mod at this repository,
and run again. A test that passes in the baseline and does not pass in the second
run is a regression candidate; compile failures are reported per package.
"""
import json, os, re, subprocess, sys, tempfile, time
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
V1 = "github.com/go-xml-experiment/xml/v1"
ROOT_MOD = "github.com/go-xml-experiment/xml"


def sh(cmd, cwd, env=None, timeout=3600, check=False):
    e = dict(os.environ)
    if env:
        e.update(env)
    p = subprocess.run(cmd, cwd=cwd, env=e, capture_output=True, text=True, timeout=timeout)
    if check and p.returncode:
        raise RuntimeError(f"{cmd}: {p.stderr[-2000:]}")
    return p


def run_tests(d, pattern="./...", env=None, mod="-mod=mod"):
    t0 = time.time()
    p = sh(["go", "test", "-json", "-count=1", "-timeout", "20m", "-vet=off", mod] + pattern.split(), d, env=env, timeout=7200)
    res, pkgs, out = {}, {}, {}
    failure = re.compile(r"FAIL\s+(\S+)\s+\[(?:build|setup) failed\]")
    build_failed = set(failure.findall(p.stderr))
    for line in p.stdout.splitlines():
        try:
            ev = json.loads(line)
        except ValueError:
            build_failed.update(failure.findall(line))
            continue
        pk, test, act = ev.get("Package"), ev.get("Test"), ev.get("Action")
        if test:
            key = f"{pk}.{test}"
            if act in ("pass", "fail", "skip"):
                res[key] = act
            elif act == "output":
                out.setdefault(key, []).append(ev.get("Output", ""))
        elif act in ("pass", "fail", "skip"):
            pkgs[pk] = act
        elif act == "output":
            output = ev.get("Output", "")
            out.setdefault(pk, []).append(output)
            build_failed.update(failure.findall(output))
    return {"returncode": p.returncode, "tests": res, "pkgs": pkgs, "output": {k: "".join(v)[-3000:] for k, v in out.items()},
            "build_failed": sorted(build_failed), "stderr": p.stderr[-4000:], "stdout_tail": "".join(l for l in p.stdout.splitlines(True) if not l.startswith("{"))[-3000:], "seconds": round(time.time() - t0, 1)}


def rewrite_imports(d):
    p = sh(["go", "run", "./tools/rewrite_imports.go", str(Path(d).resolve()), V1], REPO, check=True)
    return int(p.stdout)


def main():
    work, report = Path(sys.argv[1]).resolve(), Path(sys.argv[2])
    work.mkdir(parents=True, exist_ok=True)
    mods = [a.split("=", 1) for a in sys.argv[3:]]  # NAME=URL or NAME=URL#"pkg pattern ..."
    out = json.load(open(report)) if report.exists() else {}
    failed = False
    for name, url in mods:
        url, _, pattern = url.partition("#")
        pattern = pattern or "./..."
        with tempfile.TemporaryDirectory(dir=work) as tmp:
            d = Path(tmp) / "module"
            r = {"url": url}
            sh(["git", "clone", "--depth", "1", "--", url, str(d)], Path.cwd(), check=True)
            r["commit"] = sh(["git", "rev-parse", "HEAD"], d).stdout.strip()
            r["files_importing_encoding_xml"] = int(sh(["sh", "-c", "grep -rl '\"encoding/xml\"' --include=*.go . | grep -v vendor | wc -l"], d).stdout.strip() or 0)
            gomod = d / "go.mod"
            if not gomod.exists():
                failed = True
                r["error"] = "no go.mod"
                print(name, r["error"], file=sys.stderr)
                out[name] = r
                report.write_text(json.dumps(out, indent=1))
                continue
            sh(["go", "mod", "download"], d)
            r["baseline"] = run_tests(d, pattern)
            # variant
            r["rewritten_files"] = rewrite_imports(d)
            sh(["go", "mod", "edit", f"-require={ROOT_MOD}@v0.0.0", f"-replace={ROOT_MOD}={REPO}"], d, check=True)
            # Replace encoding/xml in the whole dependency graph, as a toolchain-level
            # change would: vendor every dependency and rewrite the vendored sources too.
            # A package that passes an xml.Decoder to a dependency would not compile otherwise.
            vend = d / "vendor"
            # the module may not use the v1 package itself, so make it a dependency for vendoring
            stub = d / "zzecosystem"
            stub.mkdir(exist_ok=True)
            (stub / "stub.go").write_text('package zzecosystem\n\nimport _ "' + V1 + '"\n')
            sh(["go", "mod", "tidy", "-e"], d)
            pv = sh(["go", "mod", "vendor"], d)
            r["vendor_error"] = pv.stderr[-1500:] if pv.returncode else ""
            r["rewritten_vendor_files"] = rewrite_imports(vend) if pv.returncode == 0 else 0
            r["v1"] = run_tests(d, pattern, mod="-mod=vendor" if pv.returncode == 0 else "-mod=mod")
            base, v1 = r["baseline"]["tests"], r["v1"]["tests"]
            r["regressions"] = sorted(k for k, v in base.items() if v == "pass" and v1.get(k) != "pass")
            r["new_failures_pkgs"] = sorted(k for k, v in r["baseline"]["pkgs"].items() if v == "pass" and r["v1"]["pkgs"].get(k) != "pass")
            r["baseline_failing"] = sorted(k for k, v in base.items() if v == "fail")
            r["counts"] = {"baseline_pass": sum(v == "pass" for v in base.values()), "baseline_fail": sum(v == "fail" for v in base.values()),
                           "v1_pass": sum(v == "pass" for v in v1.values()), "v1_fail": sum(v == "fail" for v in v1.values())}
            errors = []
            for label in ("baseline", "v1"):
                run = r[label]
                failures = [pkg for pkg, status in run["pkgs"].items() if status == "fail"]
                if run["returncode"] or failures:
                    errors.append(f"{label}: go test exited {run['returncode']}, failed packages: {failures}")
                elif not r["counts"][label + "_pass"]:
                    errors.append(f"{label}: no passing tests")
            if errors:
                failed = True
                r["error"] = "; ".join(errors)
        out[name] = r
        report.write_text(json.dumps(out, indent=1))
        if "error" in r:
            print(name, r["error"], file=sys.stderr)
            continue
        print(name, r["counts"], "regressions:", len(r["regressions"]), "build_failed:", r["v1"]["build_failed"], flush=True)

    return int(failed)


if __name__ == "__main__":
    sys.exit(main())

import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class EcosystemTest(unittest.TestCase):
    def test_relative_workdir_preserves_existing_checkout(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            existing = root / "work/sample"
            existing.mkdir(parents=True)
            marker = existing / "local.txt"
            marker.write_text("keep")
            source = root / "source"
            source.mkdir()
            (source / "go.mod").write_text("module example.org/sample\n\ngo 1.25\n")
            (source / "sample_test.go").write_text('''package sample
import (
    "testing"
    "encoding/xml" // retain this comment
)
const untouched = `line
"encoding/xml"
end`
func TestXML(t *testing.T) {
    if untouched != "line\\n\\"encoding/xml\\"\\nend" { t.Fatal(untouched) }
    var s string
    if err := xml.Unmarshal([]byte("<s>ok</s>"), &s); err != nil || s != "ok" {
        t.Fatal(s, err)
    }
}
''')
            subprocess.run(["git", "init", "-q"], cwd=source, check=True)
            subprocess.run(["git", "add", "."], cwd=source, check=True)
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.org",
                            "commit", "-qm", "fixture"], cwd=source, check=True)
            script = Path(__file__).resolve().with_name("ecosystem.py")
            subprocess.run([sys.executable, script, "work", "report.json", "sample=source"],
                           cwd=root, check=True)
            result = json.loads((root / "report.json").read_text())["sample"]
            self.assertEqual(result["rewritten_files"], 1)
            self.assertEqual(result["counts"]["baseline_pass"], 1)
            self.assertEqual(result["counts"]["v1_pass"], 1)
            self.assertEqual(marker.read_text(), "keep")
            self.assertEqual(list(existing.parent.iterdir()), [existing])

            for pattern in ("./missing", "./... -run=NoSuchTest"):
                with self.subTest(pattern=pattern):
                    run = subprocess.run([sys.executable, script, "work", "report.json",
                                          f"invalid=source#{pattern}"], cwd=root, capture_output=True, text=True)
                    self.assertNotEqual(run.returncode, 0)
                    self.assertNotIn("regressions: 0", run.stdout)
                    invalid = json.loads((root / "report.json").read_text())["invalid"]
                    self.assertIn("baseline", invalid["error"])
                    if pattern == "./missing":
                        self.assertNotEqual(invalid["baseline"]["returncode"], 0)
                        self.assertTrue(invalid["baseline"]["build_failed"])

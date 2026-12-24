package main

import (
	"bytes"
	"strings"
	"testing"
)

const sampleCommit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const sampleReceipt = `{
  "status": "ok",
  "state": "passed",
  "commit": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "sdk_commit": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
  "image_id": "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
  "log_sha256": "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
  "snapshot_sha256": "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
  "exit_code": 0,
  "updated_at": 1,
  "tests": {
    "pass": ["TestSmokeSim_B01", "TestSmokeSim_A01", "TestExisting"],
    "fail": [],
    "skip": []
  }
}`

func TestReportUsesOnlySimulatedScenariosAndProducesStableBytes(t *testing.T) {
	md, data, err := generate(strings.NewReader(sampleReceipt), sampleCommit, "0.4.0")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SIMULATED", sampleCommit, "receipt_sha256", "go test"} {
		if !bytes.Contains(md, []byte(want)) {
			t.Errorf("missing from Markdown: %s", want)
		}
	}
	a, b := bytes.Index(data, []byte("TestSmokeSim_A01")), bytes.Index(data, []byte("TestSmokeSim_B01"))
	if a < 0 || b <= a || bytes.Contains(data, []byte("TestExisting")) {
		t.Errorf("unexpected scenarios: %s", data)
	}
	permuted := strings.Replace(sampleReceipt, `"TestSmokeSim_B01", "TestSmokeSim_A01"`, `"TestSmokeSim_A01", "TestSmokeSim_B01"`, 1)
	md2, data2, err := generate(strings.NewReader(permuted), sampleCommit, "0.4.0")
	if err != nil || !bytes.Equal(md, md2) || !bytes.Equal(data, data2) {
		t.Fatal("test order changed the rendered report", err)
	}
}

func TestReportRejectsUnusableReceipts(t *testing.T) {
	for name, input := range map[string]string{
		"wrong commit":        strings.Replace(sampleReceipt, sampleCommit, strings.Repeat("f", 40), 1),
		"running":             strings.Replace(sampleReceipt, "passed", "running", 1),
		"unverified image":    strings.Replace(sampleReceipt, "sha256:", "url:", 1),
		"no scenarios":        strings.ReplaceAll(sampleReceipt, "TestSmokeSim_", "TestOther_"),
		"repeat":              strings.Replace(sampleReceipt, "TestSmokeSim_B01", "TestSmokeSim_A01", 1),
		"hidden failing test": strings.Replace(sampleReceipt, `"fail": []`, `"fail": ["TestExisting"]`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := generate(strings.NewReader(input), sampleCommit, "0.4.0"); err == nil {
				t.Fatal("accepted unusable receipt")
			}
		})
	}
}

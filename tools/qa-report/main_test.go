package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func TestReportCLI(t *testing.T) {
	if os.Getenv("QA_REPORT_TEST_CLI") == "1" {
		os.Args = append(os.Args[:1], os.Args[3:]...)
		main()
		os.Exit(0)
	}
}

// Invoke main so the same tests can exercise the original CLI before run exists.
func reportCommand(input, prefix string) (int, string, error) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestReportCLI$", "--",
		"-sha", sampleCommit, "-plugin-version", "0.4.0", "-output", prefix)
	cmd.Env = append(os.Environ(), "QA_REPORT_TEST_CLI=1")
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(output), nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(output), nil
	}
	return 0, string(output), err
}

func executeReport(t *testing.T, input string, wantCode int) ([]byte, []byte) {
	t.Helper()
	dir := t.TempDir()
	prefix := filepath.Join(dir, "report")
	code, output, err := reportCommand(input, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if code != wantCode {
		t.Errorf("exit code = %d, want %d (output %q)", code, wantCode, output)
	}
	if wantCode == 2 {
		if output != "invalid_backend_receipt\n" {
			t.Errorf("unexpected rejection diagnostic %q", output)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Errorf("refused report left output files %v (read error %v)", entries, err)
		}
		return nil, nil
	}
	var rendered [][]byte
	for _, ext := range []string{".md", ".json"} {
		data, err := os.ReadFile(prefix + ext)
		if err != nil {
			t.Fatal(err)
		}
		rendered = append(rendered, data)
	}
	return rendered[0], rendered[1]
}

func TestReportRejectsAmbiguousJSON(t *testing.T) {
	const pass = `"pass": ["TestSmokeSim_B01", "TestSmokeSim_A01", "TestExisting"]`
	const tests = `"tests":`
	const state = `"state": "passed"`
	const exit = `"exit_code": 0`
	replace := func(old, new string) string { return strings.Replace(sampleReceipt, old, new, 1) }
	extra := func(member string) string { return replace("{", "{"+member+",") }
	for _, tc := range []struct{ name, input string }{
		{"duplicate_state_failed_then_passed", replace(state, `"state": "failed", `+state)},
		{"duplicate_state_passed_then_failed", strings.Replace(
			receiptWithResult("failed", 1, passedScenarios, "[]", "[]"),
			`"state": "failed"`, state+`, "state": "failed"`, 1)},
		{"duplicate_state_escape", replace(state, `"\u0073tate": "failed", `+state)},
		{"duplicate_exit_code", replace(exit, `"exit_code": 1, `+exit)},
		{"duplicate_status", extra(`"status": "blocked"`)},
		{"duplicate_commit", extra(`"commit": "different"`)},
		{"duplicate_tests", extra(`"tests": {"fail": ["TestExisting"]}`)},
		{"duplicate_pass", replace(pass, `"pass": [], `+pass)},
		{"duplicate_fail", replace(`"fail": []`, `"fail": ["TestExisting"], "fail": []`)},
		{"duplicate_skip", replace(`"skip": []`, `"skip": ["TestExisting"], "skip": []`)},
		{"duplicate_in_unknown_object", extra(`"other": {"nested": {"state": "failed", "state": "passed"}}`)},
		{"duplicate_in_array_object", extra(`"other": [{"state": "failed", "state": "passed"}]`)},
		{"casefold_in_array_object", extra(`"other": [{"state": "failed", "ſtate": "passed"}]`)},
		{"title_case_state", replace(state, `"State": "passed"`)},
		{"uppercase_state", replace(state, `"STATE": "passed"`)},
		{"unicode_state", replace(state, `"ſtate": "passed"`)},
		{"unicode_status", replace(`"status":`, `"ſtatus":`)},
		{"case_exit_code", replace(exit, `"Exit_Code": 0`)},
		{"unicode_sdk_commit", replace(`"sdk_commit":`, `"sdK_commit":`)},
		{"case_tests", replace(tests, `"TESTS":`)},
		{"case_pass", replace(`"pass":`, `"PASS":`)},
		{"case_fail", replace(`"fail":`, `"Fail":`)},
		{"unicode_skip", replace(`"skip":`, `"ſkip":`)},
		{"mixed_case_same_object", replace(state, `"state": "failed", "State": "passed"`)},
		{"unknown_root", extra(`"other": "failed"`)},
		{"unknown_tests", replace(pass, `"other": ["TestExisting"], `+pass)},
		{"number_state", replace(state, `"state": 1`)},
		{"string_exit_code", replace(exit, `"exit_code": "0"`)},
		{"floating_exit_code", replace(exit, `"exit_code": 0.0`)},
		{"array_tests", strings.Split(sampleReceipt, tests)[0] + tests + "[]}"},
		{"object_fail", replace(`"fail": []`, `"fail": {}`)},
		{"integer_pass_element", replace(`["TestSmokeSim_B01"`, "[1")},
		{"null_pass_element", replace(`["TestSmokeSim_B01"`, "[null")},
		{"null_state", replace(state, `"state": null`)},
		{"null_status", replace(`"status": "ok"`, `"status": null`)},
		{"null_commit", replace(`"commit": "`+sampleCommit+`"`, `"commit": null`)},
		{"null_exit_code", replace(exit, `"exit_code": null`)},
		{"null_tests", strings.Split(sampleReceipt, tests)[0] + tests + "null}"},
		{"null_pass", replace(pass, `"pass": null`)},
		{"null_fail", replace(`"fail": []`, `"fail": null`)},
		{"null_skip", replace(`"skip": []`, `"skip": null`)},
		{"negative_exit_code", receiptWithResult("failed", -1, passedScenarios, "[]", "[]")},
		{"overflow_exit_code", receiptWithResult("failed", 256, passedScenarios, "[]", "[]")},
		{"huge_exit_code", replace(exit, `"exit_code": 1e20`)},
		{"array_root", "[" + sampleReceipt + "]"},
		{"null_root", "null"},
		{"trailing_object", sampleReceipt + "{}"},
		{"trailing_garbage", sampleReceipt + " x"},
		{"excessive_depth", extra(`"task_id":` + strings.Repeat("[", 33) + "null" + strings.Repeat("]", 33))},
		{"truncated", sampleReceipt[:len(sampleReceipt)-1]},
		{"bom", "\xef\xbb\xbf" + sampleReceipt},
		{"invalid_utf8", replace("TestExisting", "Test\xff")},
		{"unpaired_high_surrogate", replace("TestExisting", `Test\ud800`)},
		{"unpaired_low_surrogate", replace("TestExisting", `Test\udfff`)},
	} {
		t.Run(tc.name, func(t *testing.T) { executeReport(t, tc.input, 2) })
	}
}

func TestStrictJSONWalksNestedObjectsAndArrays(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		want        bool
	}{
		{"different_objects", `{"task_id": [{"key": 1}, {"key": 2}]}`, true},
		{"nested_duplicate", `{"task_id": {"outer": {"key": 1, "key": 2}}}`, false},
		{"array_duplicate", `{"task_id": [{"key": 1, "key": 2}]}`, false},
		{"array_casefold", `{"task_id": [{"key": 1, "Key": 2}]}`, false},
		{"depth_limit", `{"task_id":` + strings.Repeat("[", 33) + "null" + strings.Repeat("]", 33) + "}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := strictReceiptJSON([]byte(tc.input)); got != tc.want {
				t.Errorf("strictReceiptJSON = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestReportAcceptsFormattingAndObservedMetadata(t *testing.T) {
	md, data := executeReport(t, sampleReceipt, 0)
	input := strings.Replace(sampleReceipt, "{", `{"repository_id":"fixture","step_id":"fixture","task_id":"fixture",`, 1)
	var content map[string]any
	if err := json.Unmarshal([]byte(input), &content); err != nil {
		t.Fatal(err)
	}
	reordered, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	gotMD, gotData := executeReport(t, string(reordered), 0)
	if !bytes.Equal(md, gotMD) || !bytes.Equal(data, gotData) {
		t.Fatal("JSON formatting or administrative metadata changed the report")
	}
	for _, name := range []string{`Test\ud83d\ude00`, `Test\\ud800`, `Test\ufffd`} {
		input := strings.Replace(sampleReceipt, "TestExisting", name, 1)
		executeReport(t, input, 0)
	}
}

func receiptWithResult(state string, exitCode int, pass, fail, skip string) string {
	return strings.NewReplacer(
		`"state": "passed"`, fmt.Sprintf(`"state": %q`, state),
		`"exit_code": 0`, fmt.Sprintf(`"exit_code": %d`, exitCode),
		`["TestSmokeSim_B01", "TestSmokeSim_A01", "TestExisting"]`, pass,
		`"fail": []`, `"fail": `+fail,
		`"skip": []`, `"skip": `+skip,
	).Replace(sampleReceipt)
}

type renderedResult struct {
	Schema     int    `json:"schema_version"`
	Result     string `json:"result"`
	ReceiptSHA string `json:"receipt_sha256"`
	Backend    *struct {
		State    string `json:"state"`
		ExitCode *int   `json:"exit_code"`
		Counts   struct {
			Passed  int `json:"passed"`
			Failed  int `json:"failed"`
			Skipped int `json:"skipped"`
		} `json:"counts"`
		FailedOutside  []string `json:"failed_outside_scenarios"`
		SkippedOutside []string `json:"skipped_outside_scenarios"`
	} `json:"backend"`
	Scenarios []scenario `json:"scenarios"`
}

func decodeReport(t *testing.T, data []byte) renderedResult {
	t.Helper()
	var got renderedResult
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func requireResult(t *testing.T, data []byte, want string) renderedResult {
	t.Helper()
	got := decodeReport(t, data)
	if got.Schema != 2 || got.Result != want || got.Backend == nil || got.Backend.ExitCode == nil {
		t.Fatalf("want schema 2 with result %q and backend evidence, got %s", want, data)
	}
	return got
}

const passedScenarios = `["TestSmokeSim_A01", "TestSmokeSim_B01"]`
const failedOutside = `["TestExisting"]`

func TestReportV2Passed(t *testing.T) {
	md, data := executeReport(t, sampleReceipt, 0)
	got := requireResult(t, data, "passed")
	if got.Backend.State != "passed" || *got.Backend.ExitCode != 0 ||
		got.Backend.Counts.Passed != 3 || got.Backend.Counts.Failed != 0 || got.Backend.Counts.Skipped != 0 {
		t.Fatalf("wrong backend evidence: %+v", got.Backend)
	}
	if bytes.Contains(md, []byte("NON CONFORME")) {
		t.Fatal("passing report marked nonconforming")
	}
}

func TestReportV2FailedOutsideScenarios(t *testing.T) {
	md, data := executeReport(t, receiptWithResult("failed", 1, passedScenarios, failedOutside, "[]"), 1)
	got := requireResult(t, data, "failed")
	if !slices.Equal(got.Backend.FailedOutside, []string{"TestExisting"}) ||
		!bytes.Contains(md, []byte("NON CONFORME")) || !bytes.Contains(md, []byte("TestExisting")) {
		t.Fatal("backend failure outside the scenarios is missing")
	}
}

func TestReportV2FailedScenario(t *testing.T) {
	input := receiptWithResult("failed", 1, `["TestSmokeSim_B01", "TestExisting"]`, `["TestSmokeSim_A01"]`, "[]")
	_, data := executeReport(t, input, 1)
	got := requireResult(t, data, "failed")
	if !slices.Contains(got.Scenarios, scenario{ID: "TestSmokeSim_A01", Result: "failed"}) {
		t.Fatal("failed scenario is missing")
	}
}

func TestReportV2RejectsInconsistentReceipts(t *testing.T) {
	for name, input := range map[string]string{
		"failed_without_failure_or_skip": strings.Replace(sampleReceipt, `"passed"`, `"failed"`, 1),
		"passed_with_nonzero_exit_code":  strings.Replace(sampleReceipt, `"exit_code": 0`, `"exit_code": 1`, 1),
		"missing_tests":                  strings.Split(sampleReceipt, ",\n  \"tests\"")[0] + "}",
		"missing_pass":                   strings.Replace(sampleReceipt, `"pass": ["TestSmokeSim_B01", "TestSmokeSim_A01", "TestExisting"],`, "", 1),
		"missing_fail":                   strings.Replace(sampleReceipt, `"fail": [],`, "", 1),
		"null_skip":                      strings.Replace(sampleReceipt, `"skip": []`, `"skip": null`, 1),
		"missing_exit_code":              strings.Replace(sampleReceipt, `"exit_code": 0,`, "", 1),
		"duplicate_outside_scenarios":    receiptWithResult("failed", 1, `["TestSmokeSim_A01", "TestExisting"]`, failedOutside, "[]"),
		"newline_in_identity":            receiptWithResult("failed", 1, passedScenarios, `["Test\nExisting"]`, "[]"),
		"invalid_utf8_in_identity":       strings.Replace(sampleReceipt, "TestExisting", "Test\xff", 1),
	} {
		t.Run(name, func(t *testing.T) { executeReport(t, input, 2) })
	}
}

func TestReportV2SkippedTests(t *testing.T) {
	t.Run("outside", func(t *testing.T) {
		_, data := executeReport(t, receiptWithResult("failed", 0, passedScenarios, "[]", failedOutside), 1)
		got := requireResult(t, data, "incomplete")
		if !slices.Equal(got.Backend.SkippedOutside, []string{"TestExisting"}) {
			t.Fatal("skipped test outside the scenarios is missing")
		}
	})
	t.Run("scenario", func(t *testing.T) {
		input := receiptWithResult("failed", 0, `["TestSmokeSim_B01", "TestExisting"]`, "[]", `["TestSmokeSim_A01"]`)
		_, data := executeReport(t, input, 1)
		got := requireResult(t, data, "incomplete")
		if !slices.Contains(got.Scenarios, scenario{ID: "TestSmokeSim_A01", Result: "skipped"}) {
			t.Fatal("skipped scenario is missing")
		}
	})
}

func TestReportV2MarkdownMatchesJSON(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		code        int
	}{
		{"passed", sampleReceipt, 0},
		{"outside_failure", receiptWithResult("failed", 1, passedScenarios, failedOutside, "[]"), 1},
		{"scenario_failure", receiptWithResult("failed", 1, `["TestSmokeSim_B01"]`, `["TestSmokeSim_A01"]`, "[]"), 1},
		{"outside_skip", receiptWithResult("failed", 0, passedScenarios, "[]", failedOutside), 1},
		{"scenario_skip", receiptWithResult("failed", 0, `["TestSmokeSim_B01"]`, "[]", `["TestSmokeSim_A01"]`), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			md, data := executeReport(t, tc.input, tc.code)
			got := decodeReport(t, data)
			if got.Backend == nil || got.Backend.ExitCode == nil || got.Result == "" || got.ReceiptSHA == "" {
				t.Fatal("missing JSON result or backend evidence")
			}
			counts := got.Backend.Counts
			lines := strings.Split(string(md), "\n")
			for _, line := range []string{
				fmt.Sprintf("Résultat global \x60%s\x60", got.Result),
				fmt.Sprintf("Backend Go : état \x60%s\x60, code de sortie \x60%d\x60, réussis %d, échecs %d, ignorés %d",
					got.Backend.State, *got.Backend.ExitCode, counts.Passed, counts.Failed, counts.Skipped),
				fmt.Sprintf("- Empreinte du rapport (\x60receipt_sha256\x60) \x60%s\x60", got.ReceiptSHA),
			} {
				if !slices.Contains(lines, line) {
					t.Errorf("missing Markdown line %q", line)
				}
			}
			for _, name := range append(got.Backend.FailedOutside, got.Backend.SkippedOutside...) {
				if !slices.Contains(lines, "- \x60"+name+"\x60") {
					t.Errorf("missing Markdown identity %q", name)
				}
			}
			if bytes.Contains(md, []byte("NON CONFORME")) != (tc.code != 0) {
				t.Fatal("wrong conformity indication")
			}
		})
	}
}

func TestReportV2DeterminismAndReceiptHash(t *testing.T) {
	input := receiptWithResult("failed", 1, passedScenarios, `["TestZ", "TestA"]`, `["TestY", "TestB"]`)
	permuted := strings.NewReplacer(
		passedScenarios, `["TestSmokeSim_B01", "TestSmokeSim_A01"]`,
		`["TestZ", "TestA"]`, `["TestA", "TestZ"]`,
		`["TestY", "TestB"]`, `["TestB", "TestY"]`,
	).Replace(input)
	md, data := executeReport(t, input, 1)
	md2, data2 := executeReport(t, permuted, 1)
	if !bytes.Equal(md, md2) || !bytes.Equal(data, data2) {
		t.Error("reordering receipt identities changed the report")
	}

	// These receipts have identical scenario results and counts.
	_, failed1 := executeReport(t, receiptWithResult("failed", 1, passedScenarios, "[]", "[]"), 1)
	_, failed2 := executeReport(t, receiptWithResult("failed", 2, passedScenarios, "[]", "[]"), 1)
	_, passed := executeReport(t, receiptWithResult("passed", 0, passedScenarios, "[]", "[]"), 0)
	firstHash := decodeReport(t, failed1).ReceiptSHA
	if firstHash == decodeReport(t, failed2).ReceiptSHA || firstHash == decodeReport(t, passed).ReceiptSHA {
		t.Error("receipt_sha256 did not reflect the backend exit code or state")
	}
}

func TestReportV2CompilationFailure(t *testing.T) {
	_, data := executeReport(t, receiptWithResult("failed", 2, passedScenarios, "[]", "[]"), 1)
	got := requireResult(t, data, "failed")
	if *got.Backend.ExitCode != 2 || got.Backend.State != "failed" {
		t.Fatalf("wrong backend evidence: %+v", got.Backend)
	}
}

func TestReportV2RefusesExistingOutput(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "report")
	if err := os.WriteFile(prefix+".md", []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	code, _, err := reportCommand(sampleReceipt, prefix)
	if err != nil || code != 2 {
		t.Errorf("existing output: exit code %d, error %v", code, err)
	}
	if _, err := os.Stat(prefix + ".json"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("refusal left a JSON output (stat error %v)", err)
	}
	if data, err := os.ReadFile(prefix + ".md"); err != nil || string(data) != "previous" {
		t.Errorf("refusal modified existing output (read error %v)", err)
	}
}

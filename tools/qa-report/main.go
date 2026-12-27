// qa-report renders a Go Backend receipt for the simulated Telegram SMOKE tests.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const reproduction = "go test -count=1 -json -run '^TestSmokeSim_' ./server/..."
const maxReceiptSize = 4 << 20

var (
	gitSHA   = regexp.MustCompile(`^[a-f0-9]{40}$`)
	digest   = regexp.MustCompile(`^[a-f0-9]{64}$`)
	version  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([+-][A-Za-z0-9.-]+)?$`)
	testName = regexp.MustCompile(`^TestSmokeSim_[A-Za-z0-9_/.-]+$`)
)

type backendReceipt struct {
	Status   string `json:"status"`
	State    string `json:"state"`
	Commit   string `json:"commit"`
	SDK      string `json:"sdk_commit"`
	Image    string `json:"image_id"`
	Log      string `json:"log_sha256"`
	Snapshot string `json:"snapshot_sha256"`
	ExitCode *int   `json:"exit_code"`
	Updated  int64  `json:"updated_at"`
	Tests    struct {
		Pass []string `json:"pass"`
		Fail []string `json:"fail"`
		Skip []string `json:"skip"`
	} `json:"tests"`
}

type scenario struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

type testCounts struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

type backendResult struct {
	State          string     `json:"state"`
	ExitCode       int        `json:"exit_code"`
	Counts         testCounts `json:"counts"`
	FailedOutside  []string   `json:"failed_outside_scenarios"`
	SkippedOutside []string   `json:"skipped_outside_scenarios"`
}

type report struct {
	Schema     int           `json:"schema_version"`
	Label      string        `json:"label"`
	Result     string        `json:"result"`
	Backend    backendResult `json:"backend"`
	Commit     string        `json:"sha"`
	SDK        string        `json:"sdk_commit"`
	Image      string        `json:"image_id"`
	Plugin     string        `json:"plugin_version"`
	ProofLog   string        `json:"log_sha256"`
	Snapshot   string        `json:"snapshot_sha256"`
	Repeat     string        `json:"reproduction"`
	Scenarios  []scenario    `json:"scenarios"`
	Limit      string        `json:"limit"`
	Completed  string        `json:"completed_at,omitempty"`
	ReceiptSHA string        `json:"receipt_sha256,omitempty"`
}

func generate(input io.Reader, commit, pluginVersion string) ([]byte, []byte, error) {
	md, data, _, err := generateReport(input, commit, pluginVersion)
	return md, data, err
}

func generateReport(input io.Reader, commit, pluginVersion string) ([]byte, []byte, string, error) {
	doc, err := io.ReadAll(io.LimitReader(input, maxReceiptSize+1))
	if err != nil {
		return nil, nil, "", err
	}
	var receipt backendReceipt
	if len(doc) > maxReceiptSize || !utf8.Valid(doc) || json.Unmarshal(doc, &receipt) != nil {
		return nil, nil, "", errors.New("invalid Go Backend receipt JSON")
	}
	if !gitSHA.MatchString(commit) || receipt.Commit != commit || !version.MatchString(pluginVersion) ||
		!gitSHA.MatchString(receipt.SDK) || !strings.HasPrefix(receipt.Image, "sha256:") ||
		!digest.MatchString(strings.TrimPrefix(receipt.Image, "sha256:")) ||
		!digest.MatchString(receipt.Log) || !digest.MatchString(receipt.Snapshot) {
		return nil, nil, "", errors.New("receipt identity or proof digest is invalid")
	}
	if receipt.Status != "ok" || receipt.ExitCode == nil ||
		(receipt.State != "passed" && receipt.State != "failed") {
		return nil, nil, "", errors.New("a finalized Go Backend test receipt is required")
	}
	if receipt.Tests.Pass == nil || receipt.Tests.Fail == nil || receipt.Tests.Skip == nil {
		return nil, nil, "", errors.New("all three test lists are required")
	}

	counts := testCounts{Passed: len(receipt.Tests.Pass), Failed: len(receipt.Tests.Fail), Skipped: len(receipt.Tests.Skip)}
	var result string
	switch {
	case *receipt.ExitCode != 0 || counts.Failed != 0:
		result = "failed"
	case counts.Skipped != 0:
		result = "incomplete"
	default:
		result = "passed"
	}
	if (receipt.State == "passed") != (result == "passed") || (receipt.State == "passed" && counts.Passed == 0) {
		return nil, nil, "", errors.New("inconsistent Go Backend receipt")
	}

	r := report{Schema: 2, Label: "SIMULATED", Result: result, Commit: commit, SDK: receipt.SDK, Image: receipt.Image,
		Backend: backendResult{State: receipt.State, ExitCode: *receipt.ExitCode, Counts: counts,
			FailedOutside: []string{}, SkippedOutside: []string{}},
		Plugin: pluginVersion, ProofLog: receipt.Log, Snapshot: receipt.Snapshot, Repeat: reproduction,
		Limit: "Faux Bot API et double du SDK. Réserves de recette RÉEL ouvertes."}
	seen := map[string]bool{}
	for _, group := range []struct {
		result  string
		tests   []string
		outside *[]string
	}{{"passed", receipt.Tests.Pass, nil}, {"failed", receipt.Tests.Fail, &r.Backend.FailedOutside},
		{"skipped", receipt.Tests.Skip, &r.Backend.SkippedOutside}} {
		for _, name := range group.tests {
			if name == "" || strings.ContainsFunc(name, unsafeIdentityRune) || seen[name] {
				return nil, nil, "", errors.New("invalid or duplicate test identity")
			}
			seen[name] = true
			if !strings.HasPrefix(name, "TestSmokeSim_") {
				if group.outside != nil {
					*group.outside = append(*group.outside, name)
				}
				continue
			}
			if !testName.MatchString(name) {
				return nil, nil, "", errors.New("invalid simulated test identity")
			}
			r.Scenarios = append(r.Scenarios, scenario{ID: name, Result: group.result})
		}
	}
	if len(r.Scenarios) == 0 {
		return nil, nil, "", errors.New("receipt has no simulated SMOKE test")
	}
	slices.SortFunc(r.Scenarios, func(a, b scenario) int { return strings.Compare(a.ID, b.ID) })
	slices.Sort(r.Backend.FailedOutside)
	slices.Sort(r.Backend.SkippedOutside)

	canonical, err := json.Marshal(r)
	if err != nil {
		return nil, nil, "", err
	}
	r.ReceiptSHA = fmt.Sprintf("%x", sha256.Sum256(canonical))
	if receipt.Updated > 0 {
		r.Completed = time.Unix(receipt.Updated, 0).UTC().Format(time.RFC3339)
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, nil, "", err
	}
	return markdown(r), append(data, '\n'), r.Result, nil
}

func unsafeIdentityRune(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

func markdown(r report) []byte {
	var out bytes.Buffer
	fmt.Fprintln(&out, "# Rapport de recette SIMULATED (SIMULÉ)")
	fmt.Fprintf(&out, "\nRésultat global \x60%s\x60\n\n", r.Result)
	c := r.Backend.Counts
	fmt.Fprintf(&out, "Backend Go : état \x60%s\x60, code de sortie \x60%d\x60, réussis %d, échecs %d, ignorés %d\n",
		r.Backend.State, r.Backend.ExitCode, c.Passed, c.Failed, c.Skipped)
	if r.Result != "passed" {
		fmt.Fprintln(&out, "\n**NON CONFORME : ce rapport ne vaut pas validation.**")
	}
	fmt.Fprintf(&out, "\n- SHA testé \x60%s\x60\n- SDK \x60%s\x60\n- Image \x60%s\x60\n- Version du plugin \x60%s\x60\n", r.Commit, r.SDK, r.Image, r.Plugin)
	if r.Completed != "" {
		fmt.Fprintf(&out, "- Reçu Go Backend mis à jour le %s\n", r.Completed)
	}
	fmt.Fprintf(&out, "- Snapshot \x60%s\x60\n- Journal Go Backend \x60%s\x60\n- Empreinte du rapport (\x60receipt_sha256\x60) \x60%s\x60\n", r.Snapshot, r.ProofLog, r.ReceiptSHA)
	fmt.Fprintln(&out, "\n| Scénario | SIMULÉ | RÉEL |\n| --- | --- | --- |")
	for _, row := range r.Scenarios {
		fmt.Fprintf(&out, "| %s | %s | À recetter |\n", row.ID, row.Result)
	}
	writeIdentities(&out, "Tests hors scénarios en échec", r.Backend.FailedOutside)
	writeIdentities(&out, "Tests hors scénarios ignorés", r.Backend.SkippedOutside)
	fmt.Fprintf(&out, "\n%s\n\nReproduction avec le SDK épinglé et un environnement autorisant la boucle locale.\n\n\x60\x60\x60sh\n%s\n\x60\x60\x60\n", r.Limit, r.Repeat)
	return out.Bytes()
}

func writeIdentities(out *bytes.Buffer, title string, names []string) {
	fmt.Fprintf(out, "\n## %s\n\n", title)
	if len(names) == 0 {
		fmt.Fprintln(out, "aucun")
	}
	for _, name := range names {
		// Code spans keep Markdown punctuation literal, including embedded backticks.
		width := 1
		for _, run := range strings.FieldsFunc(name, func(r rune) bool { return r != '\x60' }) {
			width = max(width, len(run)+1)
		}
		fence := strings.Repeat("\x60", width)
		if width > 1 || (strings.HasPrefix(name, " ") && strings.HasSuffix(name, " ") && strings.TrimSpace(name) != "") {
			name = " " + name + " "
		}
		fmt.Fprintf(out, "- %s%s%s\n", fence, name, fence)
	}
}

func writeOutput(path string, contents []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".qa-report-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(contents)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	// Publish only complete files and refuse to replace an existing report.
	return os.Link(temp.Name(), path)
}

func run(args []string, stdin io.Reader, stderr io.Writer) int {
	flags := flag.NewFlagSet("qa-report", flag.ContinueOnError)
	flags.SetOutput(stderr)
	commit := flags.String("sha", "", "SHA complet du commit testé")
	pluginVersion := flags.String("plugin-version", "", "version du paquet de ce commit")
	out := flags.String("output", "report", "nouveau préfixe pour les fichiers Markdown et JSON")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage : qa-report -sha SHA -plugin-version VERSION [-output PRÉFIXE]")
		flags.PrintDefaults()
		fmt.Fprintln(stderr, "Codes : 0 rapports conformes, 1 rapports non conformes, 2 entrée ou écriture refusée.")
	}
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(stderr, "invalid_arguments")
		return 2
	}
	md, data, result, err := generateReport(stdin, *commit, *pluginVersion)
	if err != nil {
		fmt.Fprintln(stderr, "invalid_backend_receipt")
		return 2
	}
	jsonPath := *out + ".json"
	if err := writeOutput(jsonPath, data); err != nil {
		fmt.Fprintln(stderr, "report_write_failed")
		return 2
	}
	if err := writeOutput(*out+".md", md); err != nil {
		if err := os.Remove(jsonPath); err != nil {
			fmt.Fprintln(stderr, "report_cleanup_failed")
			return 2
		}
		fmt.Fprintln(stderr, "report_write_failed")
		return 2
	}
	if result != "passed" {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stderr))
}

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
	"regexp"
	"slices"
	"strings"
	"time"
)

const reproduction = "go test -count=1 -json -run '^TestSmokeSim_' ./server/..."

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

type report struct {
	Schema     int        `json:"schema_version"`
	Label      string     `json:"label"`
	Commit     string     `json:"sha"`
	SDK        string     `json:"sdk_commit"`
	Image      string     `json:"image_id"`
	Plugin     string     `json:"plugin_version"`
	ProofLog   string     `json:"log_sha256"`
	Snapshot   string     `json:"snapshot_sha256"`
	Repeat     string     `json:"reproduction"`
	Scenarios  []scenario `json:"scenarios"`
	Limit      string     `json:"limit"`
	Completed  string     `json:"completed_at,omitempty"`
	ReceiptSHA string     `json:"receipt_sha256,omitempty"`
}

func generate(input io.Reader, commit, pluginVersion string) ([]byte, []byte, error) {
	doc, err := io.ReadAll(io.LimitReader(input, 4<<20))
	if err != nil {
		return nil, nil, err
	}
	var receipt backendReceipt
	if err := json.Unmarshal(doc, &receipt); err != nil {
		return nil, nil, errors.New("invalid Go Backend receipt JSON")
	}
	if !gitSHA.MatchString(commit) || receipt.Commit != commit || !version.MatchString(pluginVersion) ||
		!gitSHA.MatchString(receipt.SDK) || !strings.HasPrefix(receipt.Image, "sha256:") ||
		!digest.MatchString(strings.TrimPrefix(receipt.Image, "sha256:")) ||
		!digest.MatchString(receipt.Log) || !digest.MatchString(receipt.Snapshot) {
		return nil, nil, errors.New("receipt identity or proof digest is invalid")
	}
	if receipt.Status != "ok" || receipt.ExitCode == nil ||
		(receipt.State != "passed" && receipt.State != "failed") {
		return nil, nil, errors.New("a finalized Go Backend test receipt is required")
	}
	if receipt.State == "passed" && (*receipt.ExitCode != 0 || len(receipt.Tests.Fail)+len(receipt.Tests.Skip) != 0) {
		return nil, nil, errors.New("inconsistent successful Go Backend receipt")
	}

	r := report{Schema: 1, Label: "SIMULATED", Commit: commit, SDK: receipt.SDK, Image: receipt.Image,
		Plugin: pluginVersion, ProofLog: receipt.Log, Snapshot: receipt.Snapshot, Repeat: reproduction,
		Limit: "Faux Bot API et double du SDK. Réserves de recette RÉEL ouvertes."}
	seen := map[string]bool{}
	for _, group := range []struct {
		result string
		tests  []string
	}{{"passed", receipt.Tests.Pass}, {"failed", receipt.Tests.Fail}, {"skipped", receipt.Tests.Skip}} {
		for _, name := range group.tests {
			if !strings.HasPrefix(name, "TestSmokeSim_") {
				continue
			}
			if !testName.MatchString(name) || seen[name] {
				return nil, nil, errors.New("invalid or duplicate simulated test identity")
			}
			seen[name] = true
			r.Scenarios = append(r.Scenarios, scenario{ID: name, Result: group.result})
		}
	}
	if len(r.Scenarios) == 0 {
		return nil, nil, errors.New("receipt has no simulated SMOKE test")
	}
	slices.SortFunc(r.Scenarios, func(a, b scenario) int { return strings.Compare(a.ID, b.ID) })

	canonical, err := json.Marshal(r)
	if err != nil {
		return nil, nil, err
	}
	r.ReceiptSHA = fmt.Sprintf("%x", sha256.Sum256(canonical))
	if receipt.Updated > 0 {
		r.Completed = time.Unix(receipt.Updated, 0).UTC().Format(time.RFC3339)
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return markdown(r), append(data, '\n'), nil
}

func markdown(r report) []byte {
	var out bytes.Buffer
	fmt.Fprintln(&out, "# Rapport de recette SIMULATED (SIMULÉ)")
	fmt.Fprintf(&out, "\n- SHA testé \x60%s\x60\n- SDK \x60%s\x60\n- Image \x60%s\x60\n- Version du plugin \x60%s\x60\n", r.Commit, r.SDK, r.Image, r.Plugin)
	if r.Completed != "" {
		fmt.Fprintf(&out, "- Reçu Go Backend mis à jour le %s\n", r.Completed)
	}
	fmt.Fprintf(&out, "- Snapshot \x60%s\x60\n- Journal Go Backend \x60%s\x60\n- Empreinte du rapport (\x60receipt_sha256\x60) \x60%s\x60\n", r.Snapshot, r.ProofLog, r.ReceiptSHA)
	fmt.Fprintln(&out, "\n| Scénario | SIMULÉ | RÉEL |\n| --- | --- | --- |")
	for _, row := range r.Scenarios {
		fmt.Fprintf(&out, "| %s | %s | À recetter |\n", row.ID, row.Result)
	}
	fmt.Fprintf(&out, "\n%s\n\nReproduction avec le SDK épinglé et un environnement autorisant la boucle locale.\n\n\x60\x60\x60sh\n%s\n\x60\x60\x60\n", r.Limit, r.Repeat)
	return out.Bytes()
}

func main() {
	commit := flag.String("sha", "", "SHA complet du commit testé")
	pluginVersion := flag.String("plugin-version", "", "version du paquet de ce commit")
	out := flag.String("output", "report", "préfixe des fichiers Markdown et JSON")
	flag.Parse()
	md, data, err := generate(os.Stdin, *commit, *pluginVersion)
	if err == nil {
		err = os.WriteFile(*out+".json", data, 0600)
	}
	if err == nil {
		err = os.WriteFile(*out+".md", md, 0600)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

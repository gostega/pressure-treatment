package stage

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gostega/pressure-treatment/company"
)

// The six register files blast-radius reads. The stopgap hands them over as
// the platform team's own exports, unchanged from the bundle's observed/ view.
var registerFiles = []string{
	"services.json", "service_dependencies.json", "critical_processes.json",
	"stated_service_tiers.json", "exposure_unit_usage.json", "exposure_unit_volume.json",
}

type observedIncident struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Fault struct {
		Kind     string  `json:"kind"`
		Target   string  `json:"target"`
		Severity float64 `json:"severity"`
	} `json:"fault"`
	Window struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"window"`
	Service  string             `json:"service"`
	Impaired map[string]float64 `json:"impaired"`
}

type truthSummary struct {
	ByDepth []struct {
		Parties         int                `json:"parties"`
		AffectedParties int                `json:"affected_parties"`
		LostValue       map[string]float64 `json:"lost_value"`
	} `json:"by_depth"`
	Units []struct {
		Party     string  `json:"party"`
		Product   string  `json:"product"`
		Metric    string  `json:"metric"`
		LostValue float64 `json:"lost_value"`
	} `json:"units"`
}

// dropShare is the fraction of impaired-service rows (other than the service
// that broke) a review forgets to mention: one in three, chosen by the
// world's seed so the same company stages the same way every time.
const dropShare = 3

// stopgapArtifacts writes company/ from the bundle's observed/ view and
// post-incident reviews that carry what an organisation would actually have:
// the window as its own records have it, what was seen impaired, and losses
// from finance rounded to two significant figures for the total and the
// three worst-hit units. Everything else in truth/ stays hidden (ADR 0002).
//
// The impairment table in observed/incidents/ is the world's true
// propagation, so handed over to the percent it would restore the factors
// and edges the bundle's degradations removed. The review degrades it the
// way the registers are degraded: shares rounded to quarters in words, a
// third of the rows dropped by seed. What was done is returned and recorded
// in the manifest.
func stopgapArtifacts(bundle, dst string, c company.Company, access []string) ([]Degradation, error) {
	data := filepath.Join(dst, "platform-data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		return nil, err
	}
	for _, name := range registerFiles {
		b, err := os.ReadFile(filepath.Join(bundle, "observed", name))
		if err != nil {
			return nil, fmt.Errorf("stopgap: %w", err)
		}
		if err := os.WriteFile(filepath.Join(data, name), b, 0o644); err != nil {
			return nil, err
		}
	}
	pirs := filepath.Join(dst, "post-incident-reviews")
	if err := os.MkdirAll(pirs, 0o755); err != nil {
		return nil, err
	}
	metric, err := bundleMetric(bundle)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(bundle, "observed", "incidents"))
	if err != nil {
		return nil, fmt.Errorf("stopgap: %w", err)
	}
	var pirIDs, dropped []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var inc observedIncident
		if err := readJSON(filepath.Join(bundle, "observed", "incidents", e.Name()), &inc); err != nil {
			return nil, err
		}
		if inc.Service == "" {
			continue // beyond the registers; the organisation has no record to review
		}
		var sum truthSummary
		if err := readJSON(filepath.Join(bundle, "truth", inc.ID+".summary.json"), &sum); err != nil {
			return nil, err
		}
		for _, s := range sortedKeys(inc.Impaired) {
			if s != inc.Service && keepRow(c.Seed, inc.ID, s) == false {
				delete(inc.Impaired, s)
				dropped = append(dropped, inc.ID+":"+s)
			}
		}
		md := renderPIR(inc, sum, metric, c)
		if err := os.WriteFile(filepath.Join(pirs, inc.ID+".md"), []byte(md), 0o644); err != nil {
			return nil, err
		}
		pirIDs = append(pirIDs, inc.ID)
	}
	readme := companyReadme(c, access, pirIDs)
	if err := os.WriteFile(filepath.Join(dst, "README.md"), []byte(readme), 0o644); err != nil {
		return nil, err
	}
	return []Degradation{
		{Kind: "round_losses", Note: "Finance figures in a review are rounded to two significant figures: the total, the affected count and the three worst-hit units; no other unit is named"},
		{Kind: "round_impairment", Note: "The share of requests failing per impaired service is given in words to the nearest quarter, never to the percent", Details: map[string]any{"to": "quarter"}},
		{Kind: "drop_impaired_rows", Note: "A third of the impaired services beside the one that broke go unmentioned in the review, chosen by seed", Details: map[string]any{"fraction": 1.0 / dropShare, "dropped": dropped}},
	}, nil
}

func sortedKeys(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// keepRow decides, by seed, whether a review mentions an impaired service.
func keepRow(seed int64, incident, service string) bool {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%s/%s", seed, incident, service)
	return h.Sum64()%dropShare != 0
}

// share says a fraction the way a review would: to the nearest quarter.
func share(v float64) string {
	switch {
	case v >= 0.875:
		return "all"
	case v >= 0.625:
		return "about three quarters"
	case v >= 0.375:
		return "about half"
	case v >= 0.125:
		return "about a quarter"
	default:
		return "a small share"
	}
}

func bundleMetric(bundle string) (string, error) {
	b, err := os.ReadFile(filepath.Join(bundle, "world.yaml"))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "  metric:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "  metric:")), nil
		}
	}
	return "", fmt.Errorf("%s: no spec.metric", filepath.Join(bundle, "world.yaml"))
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// round2 rounds to two significant figures: the precision a finance
// reconciliation quoted in a review would have, and coarse enough that the
// exact truth cannot be read back from it.
func round2(v float64) float64 {
	if v == 0 {
		return 0
	}
	mag := math.Pow(10, math.Floor(math.Log10(math.Abs(v)))-1)
	return math.Round(v/mag) * mag
}

func fmtInt(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	var out []byte
	for i, ch := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, ch)
	}
	return string(out)
}

func renderPIR(inc observedIncident, sum truthSummary, metric string, c company.Company) string {
	type loss struct {
		party string
		v     float64
	}
	byParty := map[string]float64{}
	for _, u := range sum.Units {
		if u.Metric == metric {
			byParty[u.Party] += u.LostValue
		}
	}
	var losses []loss
	var total float64
	for p, v := range byParty {
		if v > 0 {
			losses = append(losses, loss{p, v})
			total += v
		}
	}
	sort.Slice(losses, func(i, j int) bool {
		if losses[i].v != losses[j].v {
			return losses[i].v > losses[j].v
		}
		return losses[i].party < losses[j].party
	})
	var impaired []string
	for s := range inc.Impaired {
		impaired = append(impaired, s)
	}
	sort.Strings(impaired)

	var b strings.Builder
	fmt.Fprintf(&b, "# Post-incident review: %s (%s)\n\n", inc.Title, inc.ID)
	fmt.Fprintf(&b, "Status: reviewed. Times are UTC as recorded in the incident channel.\n\n")
	fmt.Fprintf(&b, "## Timeline\n\n- %s declared\n- %s resolved\n\n", inc.Window.Start, inc.Window.End)
	fmt.Fprintf(&b, "## What happened\n\n")
	switch inc.Fault.Kind {
	case "stop":
		fmt.Fprintf(&b, "`%s` stopped serving requests for the whole window.", inc.Service)
	case "degrade":
		fmt.Fprintf(&b, "`%s` was degraded: %s of requests to it failed over the window.", inc.Service, share(inc.Fault.Severity))
	case "starve":
		fmt.Fprintf(&b, "`%s` was starved of capacity by another workload on the same resource and effectively stopped for the window.", inc.Service)
	default:
		fmt.Fprintf(&b, "`%s` was impaired (%s).", inc.Service, inc.Fault.Kind)
	}
	fmt.Fprintf(&b, "\n\nServices the on-call saw impaired, with the share of their requests failing:\n\n")
	for _, s := range impaired {
		fmt.Fprintf(&b, "- `%s`: %s\n", s, share(inc.Impaired[s]))
	}
	fmt.Fprintf(&b, "\n## Impact\n\n")
	affected := len(losses)
	fmt.Fprintf(&b, "Finance reconciled the window afterwards. About **%s** of `%s` failed and was not recovered, across roughly %d %ss (figures rounded).\n\n",
		fmtInt(round2(total)), metric, roundCount(affected), c.ExposureUnitWord)
	if len(losses) > 0 {
		fmt.Fprintf(&b, "Worst hit:\n\n")
		for i, l := range losses {
			if i == 3 {
				break
			}
			fmt.Fprintf(&b, "- `%s`: about %s\n", l.party, fmtInt(round2(l.v)))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "## Actions\n\n- Severity review requested for `%s`.\n- Dependency map to be checked against what the on-call saw impaired.\n", inc.Service)
	return b.String()
}

// roundCount rounds a count the way a review would say it ("roughly 50").
func roundCount(n int) int {
	if n < 10 {
		return n
	}
	return int(round2(float64(n)))
}

func companyReadme(c company.Company, access []string, pirs []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — internal documents\n\n%s\n", c.Name, strings.TrimSpace(c.Brief))
	b.WriteString("\n## What is here\n\n")
	b.WriteString("- `platform-data/` — JSON exports from the admin console, as the platform team keeps them: the service list, the dependency map, the merchant-to-service usage map, and hourly attempted value per merchant. The data team updates them irregularly; nobody has re-verified the usage map in a month.\n")
	b.WriteString("- the severity framework, as exported from the same console: `platform-data/critical_processes.json` (the customer-facing processes it ranks, with their tiers and the services each depends on) and `platform-data/stated_service_tiers.json` (the tier it states per service). The prose document itself is not in this export.\n")
	fmt.Fprintf(&b, "- `post-incident-reviews/` — the reviews for the last %d incidents (%s).\n", len(pirs), strings.Join(pirs, ", "))
	b.WriteString("\nWhat you have access to today:\n\n")
	for _, a := range access {
		fmt.Fprintf(&b, "- %s\n", a)
	}
	b.WriteString("\nThere is no warehouse access and no one is on hand to answer questions.\n")
	return b.String()
}

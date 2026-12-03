package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/nais/dependencytrack/cmd/common"
	"github.com/nais/dependencytrack/pkg/dependencytrack"
	"gopkg.in/yaml.v3"
)

var cfg = &Config{
	LogLevel: "debug",
}

type Config struct {
	AdminPassword         string `json:"admin-password"`
	FrontendBaseUrl       string `json:"frontend-base-url"`
	BaseUrl               string `json:"base-url"`
	BomValidationDisabled string `json:"bom-validation-disabled"`
	DefaultAdminPassword  string `json:"default-admin-password"`
	LogLevel              string `json:"log-level"`
	UsersFile             string `json:"users-file"`
	GithubAdvisoryToken   string `json:"github-advisory-token"`
	GoogleOSVEnabled      bool   `json:"google-osv-enabled"`
	OsvEcosystems         string `json:"osv-ecosystems"`
	TrivyApiToken         string `json:"trivy-token"`
	TrivyBaseURL          string `json:"trivy-base-url"`
	TrivyIgnoreUnfixed    bool   `json:"trivy-ignore-unfixed"`
	OssIndexApiUsername   string `json:"oss-index-api-username"`
	OssIndexApiToken      string `json:"oss-index-api-token"`
	DependencytrackV5     bool   `json:"dependencytrack-v5"`

	PortfolioMetricsCadence               string `json:"portfolio-metrics-cadence"`
	VulnerabilityMetricsCadence           string `json:"vulnerability-metrics-cadence"`
	InternalComponentIdCadence            string `json:"internal-component-identification-cadence"`
	GithubAdvisoryMirrorCadence           string `json:"github-advisory-mirror-cadence"`
	OsvMirrorCadence                      string `json:"osv-mirror-cadence"`
	PortfolioVulnerabilityAnalysisCadence string `json:"portfolio-vulnerability-analysis-cadence"`
}

func (c *Config) taskSchedulerCadences() map[string]string {
	return map[string]string{
		"portfolio.metrics.update.cadence":           c.PortfolioMetricsCadence,
		"vulnerability.metrics.update.cadence":       c.VulnerabilityMetricsCadence,
		"internal.components.identification.cadence": c.InternalComponentIdCadence,
		"ghsa.mirror.cadence":                        c.GithubAdvisoryMirrorCadence,
		"osv.mirror.cadence":                         c.OsvMirrorCadence,
		"portfolio.vulnerability.analysis.cadence":   c.PortfolioVulnerabilityAnalysisCadence,
	}
}

func init() {
	flag.StringVar(&cfg.LogLevel, "log-level", cfg.LogLevel, "which log level to use, default 'info'")
	flag.StringVar(&cfg.FrontendBaseUrl, "frontend-base-url", "http://localhost:9000", "frontend base url")
	flag.StringVar(&cfg.BaseUrl, "base-url", "http://localhost:9001", "base url of dependencytrack")
	flag.StringVar(&cfg.BomValidationDisabled, "bom-validation-disabled", cfg.BomValidationDisabled, "set Dependency-Track BOM schema validation mode when explicitly set to true (disable) or false (enable); omit to leave unchanged")
	flag.StringVar(&cfg.DefaultAdminPassword, "default-admin-password", "admin", "default admin password")
	flag.StringVar(&cfg.AdminPassword, "admin-password", cfg.AdminPassword, "new admin password")
	flag.StringVar(&cfg.GithubAdvisoryToken, "github-advisory-token", cfg.GithubAdvisoryToken, "github advisory mirroring token")
	flag.StringVar(&cfg.UsersFile, "users-file", "/bootstrap/users.yaml", "file with users to create")
	flag.BoolVar(&cfg.GoogleOSVEnabled, "google-osv-enabled", cfg.GoogleOSVEnabled, "enable google osv integration")
	flag.StringVar(&cfg.OsvEcosystems, "osv-ecosystems", cfg.OsvEcosystems, "semicolon-separated OSV ecosystems to mirror; empty mirrors all")
	flag.StringVar(&cfg.TrivyApiToken, "trivy-api-token", cfg.TrivyApiToken, "trivy api token to use for scanning")
	flag.StringVar(&cfg.TrivyBaseURL, "trivy-base-url", cfg.TrivyBaseURL, "trivy base url")
	flag.BoolVar(&cfg.TrivyIgnoreUnfixed, "trivy-ignore-unfixed", cfg.TrivyIgnoreUnfixed, "ignore unfixed vulnerabilities")
	flag.StringVar(&cfg.OssIndexApiUsername, "oss-index-api-username", cfg.OssIndexApiUsername, "oss index username")
	flag.StringVar(&cfg.OssIndexApiToken, "oss-index-api-token", cfg.OssIndexApiToken, "oss index token")
	flag.BoolVar(&cfg.DependencytrackV5, "dependencytrack-v5", cfg.DependencytrackV5, "configure vulnerability sources and analyzers as Dependency-Track v5 extensions")
	flag.StringVar(&cfg.PortfolioMetricsCadence, "portfolio-metrics-cadence", cfg.PortfolioMetricsCadence, "task-scheduler portfolio.metrics.update.cadence in hours; omit to leave unchanged")
	flag.StringVar(&cfg.VulnerabilityMetricsCadence, "vulnerability-metrics-cadence", cfg.VulnerabilityMetricsCadence, "task-scheduler vulnerability.metrics.update.cadence in hours; omit to leave unchanged")
	flag.StringVar(&cfg.InternalComponentIdCadence, "internal-component-identification-cadence", cfg.InternalComponentIdCadence, "task-scheduler internal.components.identification.cadence in hours; omit to leave unchanged")
	flag.StringVar(&cfg.GithubAdvisoryMirrorCadence, "github-advisory-mirror-cadence", cfg.GithubAdvisoryMirrorCadence, "task-scheduler ghsa.mirror.cadence in hours; omit to leave unchanged")
	flag.StringVar(&cfg.OsvMirrorCadence, "osv-mirror-cadence", cfg.OsvMirrorCadence, "task-scheduler osv.mirror.cadence in hours; omit to leave unchanged")
	flag.StringVar(&cfg.PortfolioVulnerabilityAnalysisCadence, "portfolio-vulnerability-analysis-cadence", cfg.PortfolioVulnerabilityAnalysisCadence, "task-scheduler portfolio.vulnerability.analysis.cadence in hours; omit to leave unchanged")
}

func main() {
	common.ParseFlags()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer cancel()

	log, err := common.SetupLogger(cfg.LogLevel)
	if err != nil {
		log.Fatalf("setup logger: %v", err)
	}

	c, err := dependencytrack.NewManagementClient(cfg.BaseUrl, "admin", cfg.AdminPassword, log.WithField("subsystem", "client"))
	if err != nil {
		log.Fatalf("create dependencytrack client: %v", err)
	}

	err = c.ChangeAdminPassword(ctx, cfg.DefaultAdminPassword, cfg.AdminPassword)
	if err != nil {
		log.Fatalf("change admin password: %v", err)
	}

	file, err := os.ReadFile(cfg.UsersFile)
	if err != nil {
		log.Fatalf("read users file: %v", err)
	}
	type Users struct {
		Users []*dependencytrack.AdminUser `yaml:"users"`
	}
	users := &Users{}
	err = yaml.Unmarshal(file, users)
	if err != nil {
		log.Fatalf("unmarshal users file: %v", err)
	}

	team, err := c.GetTeam(ctx, "Administrators")
	if err != nil {
		log.Fatalf("get team uuid: %v", err)
	}

	if len(team.ApiKeys) == 0 {
		_, err = c.GenerateApiKey(ctx, team.Uuid)
		if err != nil {
			log.Fatalf("generate api key: %v", err)
		}
	}

	// remove users before adding to ensure passwords in sync
	err = c.RemoveAdminUsers(ctx, users.Users)
	if err != nil {
		log.Fatalf("remove users: %v", err)
	}

	err = c.CreateAdminUsers(ctx, users.Users, team.Uuid)
	if err != nil {
		log.Fatalf("create users: %v", err)
	}

	log.Info("created: users and added to Administrators team")

	props, err := c.GetConfigProperties(ctx)
	if err != nil {
		log.Fatalf("get config properties: %v", err)
	}

	var cp []dependencytrack.ConfigProperty
	for _, prop := range props {
		if cfg.GithubAdvisoryToken != "" {
			switch *prop.PropertyName {
			case "github.advisories.enabled":
				if isAlreadySet(prop.PropertyValue, "true") {
					log.Info("github advisory mirroring already enabled")
					continue
				}
				token := "true"
				prop.PropertyValue = &token
				cp = append(cp, prop)
				log.Info("added: github advisory mirroring")
			case "github.advisories.access.token":
				if isAlreadySet(prop.PropertyValue, cfg.GithubAdvisoryToken) {
					log.Info("github advisory mirroring token already set")
					continue
				}
				prop.PropertyValue = &cfg.GithubAdvisoryToken
				cp = append(cp, prop)
				log.Info("added: github advisory mirroring token")
			}
		}

		switch *prop.PropertyName {
		case "nvd.api.enabled":
			if isAlreadySet(prop.PropertyValue, "false") {
				log.Info("nvd api already disabled")
				continue
			}
			enabled := "false"
			prop.PropertyValue = &enabled
			cp = append(cp, prop)
			log.Info("disabled: nvd api")

		case "nvd.api.download.feeds":
			if isAlreadySet(prop.PropertyValue, "true") {
				log.Info("nvd api download feeds already enabled")
				continue
			}
			download := "true"
			prop.PropertyValue = &download
			cp = append(cp, prop)
			log.Info("added: nvd api download feeds")
		}

		if cfg.GoogleOSVEnabled {
			switch *prop.PropertyName {
			case "google.osv.enabled":
				ecosystems := parseEcosystemList(cfg.OsvEcosystems)
				if len(ecosystems) == 0 {
					all, err := c.GetEcosystems(ctx)
					if err != nil {
						log.Fatalf("get ecosystems: %v", err)
					}
					ecosystems = parseEcosystemList(strings.Join(all, ";"))
				}
				desired := strings.Join(ecosystems, ";")
				if desired == "" {
					log.Info("no OSV ecosystems available; leaving google.osv.enabled unchanged")
					continue
				}
				if sameEcosystemSet(prop.PropertyValue, desired) {
					log.Info("osv ecosystems already up to date")
					continue
				}
				prop.PropertyValue = &desired
				cp = append(cp, prop)
				log.Infof("updated: osv ecosystems (%d)", len(ecosystems))
			}
		}

		if cfg.TrivyApiToken != "" {
			switch *prop.PropertyName {
			case "trivy.enabled":
				if isAlreadySet(prop.PropertyValue, "true") {
					log.Info("trivy integration already enabled")
					continue
				}
				enabled := "true"
				prop.PropertyValue = &enabled
				cp = append(cp, prop)
				log.Info("added: trivy integration")
			case "trivy.api.token":
				// we cant check if the token is already set, so we just set it
				prop.PropertyValue = &cfg.TrivyApiToken
				cp = append(cp, prop)
				log.Info("added: trivy token")
			case "trivy.base.url":
				if isAlreadySet(prop.PropertyValue, cfg.TrivyBaseURL) {
					log.Info("trivy base url already set")
					continue
				}
				prop.PropertyValue = &cfg.TrivyBaseURL
				cp = append(cp, prop)
				log.Info("added: trivy base url")
			case "trivy.ignore.unfixed":
				unfixed := strconv.FormatBool(cfg.TrivyIgnoreUnfixed)
				if isAlreadySet(prop.PropertyValue, unfixed) {
					log.Infof("trivy.ignore.unfixed already set to %s", unfixed)
					continue
				}
				prop.PropertyValue = &unfixed
				cp = append(cp, prop)
				log.Infof("updated: trivy.ignore.unfixed to %s", unfixed)
			}
		}

		if cfg.FrontendBaseUrl != "" {
			switch *prop.PropertyName {
			case "base.url":
				if isAlreadySet(prop.PropertyValue, cfg.FrontendBaseUrl) {
					log.Info("general base url already set")
					continue
				}
				prop.PropertyValue = &cfg.FrontendBaseUrl
				cp = append(cp, prop)
				log.Info("added: general base url")
			}
		}

		switch *prop.PropertyName {
		case "bom.validation.mode":
			bomValidationMode, ok := resolveBomValidationMode(cfg.BomValidationDisabled)
			if !ok && cfg.BomValidationDisabled != "" {
				log.Warnf("invalid BOM_VALIDATION_DISABLED / --bom-validation-disabled value %q, expected true or false; leaving bom validation mode unchanged", cfg.BomValidationDisabled)
			}
			if ok {
				if isAlreadySet(prop.PropertyValue, bomValidationMode) {
					log.Infof("bom validation mode already set to %s", bomValidationMode)
					continue
				}
				prop.PropertyValue = &bomValidationMode
				cp = append(cp, prop)
				log.Infof("updated: bom validation mode to %s", bomValidationMode)
			}
		}

		if prop.GroupName != nil && *prop.GroupName == "task-scheduler" {
			if desired, ok := cfg.taskSchedulerCadences()[*prop.PropertyName]; ok && desired != "" {
				hours, valid := resolveCadence(desired)
				if !valid {
					log.Warnf("invalid cadence %q for %s, expected a positive integer number of hours; leaving unchanged", desired, *prop.PropertyName)
				} else if isAlreadySet(prop.PropertyValue, hours) {
					log.Infof("%s already set to %s hours", *prop.PropertyName, hours)
				} else {
					prop.PropertyValue = &hours
					cp = append(cp, prop)
					log.Infof("updated: %s to %s hours", *prop.PropertyName, hours)
				}
			}
		}

		if cfg.OssIndexApiUsername == "" || cfg.OssIndexApiToken == "" {
			switch *prop.PropertyName {
			case "ossindex.enabled":
				if isAlreadySet(prop.PropertyValue, "false") {
					log.Info("oss index integration already disabled")
					continue
				}
				enabled := "false"
				prop.PropertyValue = &enabled
				cp = append(cp, prop)
				log.Info("disabled: oss index integration")
			}
		} else {
			switch *prop.PropertyName {
			case "ossindex.enabled":
				if isAlreadySet(prop.PropertyValue, "true") {
					log.Info("oss index integration already enabled")
					continue
				}
				enabled := "true"
				prop.PropertyValue = &enabled
				cp = append(cp, prop)
				log.Info("added: oss index integration")
			case "ossindex.api.username":
				if isAlreadySet(prop.PropertyValue, cfg.OssIndexApiUsername) {
					log.Info("oss index username already set")
					continue
				}
				prop.PropertyValue = &cfg.OssIndexApiUsername
				cp = append(cp, prop)
				log.Info("added: oss index username")
			case "ossindex.api.token":
				// we cant check if the token is already set, so we just set it
				prop.PropertyValue = &cfg.OssIndexApiToken
				cp = append(cp, prop)
				log.Info("added: oss index token")
			}
		}
	}

	// only update if we have new properties
	if len(cp) > 0 {
		for _, p := range cp {
			if err = c.ConfigPropertyAggregate(ctx, p); err != nil {
				log.Fatalf("config property aggregate: %v", err)
			}
		}
		log.Info("done: config properties updated")
	}

	if cfg.DependencytrackV5 {
		if err := configureExtensions(ctx, c, extensionUpdates(cfg), log); err != nil {
			log.Fatalf("configure extensions: %v", err)
		}
		log.Info("done: extensions configured")
	}
}

func parseEcosystemList(raw string) []string {
	seen := make(map[string]struct{})
	var out []string
	for e := range strings.SplitSeq(raw, ";") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

func sameEcosystemSet(stored *string, desired string) bool {
	if stored == nil {
		return false
	}
	a := parseEcosystemList(*stored)
	b := parseEcosystemList(desired)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isAlreadySet(config *string, inputValue string) bool {
	if config == nil {
		return false
	}
	return strings.EqualFold(*config, inputValue)
}

func resolveCadence(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}

	hours, err := strconv.Atoi(value)
	if err != nil || hours <= 0 {
		return "", false
	}

	return strconv.Itoa(hours), true
}

func resolveBomValidationMode(disabled string) (string, bool) {
	disabled = strings.TrimSpace(disabled)

	if disabled == "" {
		return "", false
	}

	if strings.EqualFold(disabled, "true") {
		return "DISABLED", true
	}

	if strings.EqualFold(disabled, "false") {
		return "ENABLED", true
	}

	return "", false
}

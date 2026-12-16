/*
 * This file is part of the KubeVirt project
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * Copyright the KubeVirt Authors.
 *
 */

package main

import (
	_ "embed"
	"flag"
	"fmt"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
	"kubevirt.io/community/pkg/contributions"
	"kubevirt.io/community/pkg/orgs"
	"kubevirt.io/community/pkg/owners"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type contributionReportOptions struct {
	Org                   string `yaml:"org"`
	Repo                  string `yaml:"repo"`
	Username              string `yaml:"username"`
	GithubTokenPath       string `yaml:"githubTokenPath"`
	Months                int    `yaml:"months"`
	OrgsConfigFilePath    string `yaml:"orgsConfigFilePath"`
	OwnersFilePath        string `yaml:"ownersFilePath"`
	ReportAll             bool   `yaml:"reportAll"`
	ReportOutputFilePath  string `yaml:"reportOutputFilePath"`
	OwnersAliasesFilePath string `yaml:"ownersAliasesFilePath"`
}

func (o *contributionReportOptions) defaultOwnersAliasesPath() string {
	return filepath.Join(filepath.Dir(o.OwnersFilePath), "OWNERS_ALIASES")
}

func (o *contributionReportOptions) ownersAliasesFilePath() string {
	ownersAliasesPath := o.defaultOwnersAliasesPath()
	if o.OwnersAliasesFilePath != "" {
		ownersAliasesPath = o.OwnersAliasesFilePath
	}
	return ownersAliasesPath
}

func (o *contributionReportOptions) validate() error {
	if o.Username != "" {
		log.Infof("creating report for user %q", o.Username)
	} else if o.OrgsConfigFilePath == "" && o.OwnersFilePath == "" {
		return fmt.Errorf("username or orgs-config-file-path or owners-file-path is required")
	}
	if o.GithubTokenPath == "" {
		return fmt.Errorf("github token path is required")
	}
	return nil
}

func (o *contributionReportOptions) makeGeneratorOptions() contributions.ContributionReportGeneratorOptions {
	return contributions.ContributionReportGeneratorOptions{
		Org:             o.Org,
		Repo:            o.Repo,
		GithubTokenPath: o.GithubTokenPath,
		Months:          o.Months,
	}
}

type skipInactiveCheckConfig struct {
	Name   string   `yaml:"name"`
	Github []string `yaml:"github"`
}

type contributionReportConfig struct {
	SkipInactive map[string][]skipInactiveCheckConfig `yaml:"skipInactive"`
}

func (c *contributionReportConfig) ShouldSkip(org, repo, userName string) (bool, string) {
	var skipInactiveKey string
	if repo != "" {
		skipInactiveKey = fmt.Sprintf("%s/%s", org, repo)
	} else {
		skipInactiveKey = org
	}
	configs, exists := c.SkipInactive[skipInactiveKey]
	if !exists {
		return false, ""
	}
	for _, config := range configs {
		for _, github := range config.Github {
			if strings.EqualFold(userName, github) {
				return true, config.Name
			}
		}
	}
	return false, ""
}

const orgAdminsSkipConfigName = "orgAdmins"

// setOrgAdmins injects the given org admins as the skipInactive orgAdmins
// entry for the given org, replacing a stale orgAdmins entry from the config
// (if any) so that the skip list cannot drift from the live orgs.yaml admins.
// The entry is appended after the config entries so that existing entries
// like bots keep precedence when resolving the skip reason.
func (c *contributionReportConfig) setOrgAdmins(org string, admins []string) {
	configs := c.SkipInactive[org]
	filtered := make([]skipInactiveCheckConfig, 0, len(configs)+1)
	for _, config := range configs {
		if config.Name != orgAdminsSkipConfigName {
			filtered = append(filtered, config)
		}
	}
	c.SkipInactive[org] = append(filtered, skipInactiveCheckConfig{
		Name:   orgAdminsSkipConfigName,
		Github: admins,
	})
}

var (
	//go:embed default-config.yaml
	defaultConfigContent []byte

	defaultConfig *contributionReportConfig
)

func gatherContributionReportOptions() (*contributionReportOptions, error) {
	o := contributionReportOptions{}
	fs := flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	fs.StringVar(&o.Org, "org", "kubevirt", "org name")
	fs.StringVar(&o.Repo, "repo", "", "repo name (leave empty to create an org activity report)")
	fs.StringVar(&o.Username, "username", "", "github handle")
	fs.IntVar(&o.Months, "months", 6, "months to look back for fetching data")
	fs.StringVar(&o.GithubTokenPath, "github-token", "/etc/github/oauth", "path to github token to use")
	fs.StringVar(&o.OrgsConfigFilePath, "orgs-file-path", "../project-infra/github/ci/prow-deploy/kustom/base/configs/current/orgs/orgs.yaml", "file path to the orgs.yaml file to check")
	fs.StringVar(&o.OwnersFilePath, "owners-file-path", "", "file path to the OWNERS file to check")
	fs.BoolVar(&o.ReportAll, "report-all", false, "whether to only report inactive users or all users")
	fs.StringVar(&o.ReportOutputFilePath, "report-output-file-path", "", "file path to write the report output into")
	fs.StringVar(&o.OwnersAliasesFilePath, "owners-aliases-file-path", "", "file path to resolve OWNERS file references with")
	err := fs.Parse(os.Args[1:])
	return &o, err
}

func init() {
	log.SetFormatter(&log.JSONFormatter{})
	log.SetLevel(log.DebugLevel)

	err := yaml.Unmarshal(defaultConfigContent, &defaultConfig)
	if err != nil {
		log.Fatalf("error unmarshalling default config: %v", err)
	}
}

func main() {
	contributionReportOpts, err := gatherContributionReportOptions()
	if err != nil {
		log.Fatalf("error parsing arguments %v: %v", os.Args[1:], err)
	}
	if err = contributionReportOpts.validate(); err != nil {
		log.Fatalf("error validating arguments: %v", err)
	}

	generator, err := contributions.NewContributionReportGenerator(contributionReportOpts.makeGeneratorOptions())
	if err != nil {
		log.Fatalf("failed to create report generator: %v", err)
	}

	newCommunityReportGenerator(contributionReportOpts, generator).generateRequestedCommunityReport()
}

func newCommunityReportGenerator(contributionReportOpts *contributionReportOptions, generator *contributions.ContributionReportGenerator) *communityReportGenerator {
	communityReportGen := &communityReportGenerator{
		contributionReportOpts:      contributionReportOpts,
		contributionReportGenerator: generator,
	}
	return communityReportGen
}

type communityReportGenerator struct {
	contributionReportOpts      *contributionReportOptions
	contributionReportGenerator *contributions.ContributionReportGenerator
	reporter                    Reporter
	userNames                   []string
}

func (g *communityReportGenerator) generateRequestedCommunityReport() {
	g.determineReporterAndUserNames()
	g.generateReportPerUser()
	g.printReportSummary()
	g.handleReportOutput()
}

func (g *communityReportGenerator) determineReporterAndUserNames() {
	g.reporter = NewDefaultReporter(g.contributionReportOpts, defaultConfig)
	g.userNames = []string{g.contributionReportOpts.Username}
	if g.contributionReportOpts.Username != "" {
		return
	}

	if !g.contributionReportOpts.ReportAll {
		g.reporter = NewInactiveOnlyReporter(g.contributionReportOpts, defaultConfig)
	}

	if g.contributionReportOpts.OwnersFilePath != "" {
		ownersYAML, err := owners.ReadFile(g.contributionReportOpts.OwnersFilePath)
		if err != nil {
			log.Fatalf("invalid arguments: %v", err)
		}
		g.userNames = ownersYAML.AllReviewers()
		g.userNames = append(g.userNames, ownersYAML.AllApprovers()...)

		ownersAliasesPath := g.contributionReportOpts.ownersAliasesFilePath()
		stat, err := os.Stat(ownersAliasesPath)
		ownersAliases := &owners.OwnersAliases{}
		if err == nil && !stat.IsDir() {
			ownersAliases, err = owners.ReadAliasesFile(ownersAliasesPath)
			if err != nil {
				log.Fatalf("invalid aliases file %q: %v", ownersAliasesPath, err)
			}
		}
		g.userNames = ownersAliases.Resolve(g.userNames)
		g.userNames = uniq(g.userNames)
		sort.Strings(g.userNames)
	} else if g.contributionReportOpts.OrgsConfigFilePath != "" {
		orgsYAML, err := orgs.ReadFile(g.contributionReportOpts.OrgsConfigFilePath)
		if err != nil {
			log.Fatalf("invalid arguments: %v", err)
		}
		orgConfig := orgsYAML.Orgs[g.contributionReportOpts.Org]
		g.userNames = orgUsersToCheck(orgConfig)
		// skip org admins as a security measure so that we don't lose GitHub
		// org access; the list is derived live from the orgs file instead of
		// the default config, so it cannot go stale
		defaultConfig.setOrgAdmins(g.contributionReportOpts.Org, orgConfig.Admins)
	}
}

func uniq(elements ...[]string) []string {
	uniqMap := make(map[string]struct{})
	for _, values := range elements {
		for _, value := range values {
			uniqMap[value] = struct{}{}
		}
	}
	var uniqueValues []string
	for uniqueValue := range uniqMap {
		uniqueValues = append(uniqueValues, uniqueValue)
	}
	return uniqueValues
}

// orgUsersToCheck returns the deduplicated, sorted union of the org's members
// and admins. Admins are not part of the members list in the orgs file, but
// they are subject to the skipInactive evaluation and therefore need to get
// checked too.
func orgUsersToCheck(org orgs.Org) []string {
	users := uniq(org.Members, org.Admins)
	sort.Strings(users)
	return users
}

func (g *communityReportGenerator) generateReportPerUser() {
	for _, userName := range g.userNames {
		if g.contributionReportOpts.Username == "" {
			shouldSkip, reason := defaultConfig.ShouldSkip(g.contributionReportOpts.Org, g.contributionReportOpts.Repo, userName)
			if shouldSkip {
				log.Debugf("skipping user %s (reason: %s)", userName, reason)
				g.reporter.Skip(userName, reason)
				continue
			}
		}
		activity, err := g.contributionReportGenerator.GenerateReport(userName)
		if err != nil {
			log.Fatalf("failed to generate report: %v", err)
		}
		err = g.reporter.Report(activity, userName)
		if err != nil {
			log.Fatalf("failed to report: %v", err)
		}
	}
}

func (g *communityReportGenerator) printReportSummary() {
	_, err := fmt.Print(g.reporter.Summary())
	if err != nil {
		log.Fatalf("failed to print report summary: %v", err)
	}
}

func (g *communityReportGenerator) handleReportOutput() {
	if g.contributionReportOpts.ReportOutputFilePath != "" {
		reportBytes, err := yaml.Marshal(g.reporter.Full())
		if err != nil {
			log.Fatalf("failed to write report: %v", err)
		}
		err = os.WriteFile(g.contributionReportOpts.ReportOutputFilePath, reportBytes, 0666)
		if err != nil {
			log.Fatalf("failed to write report: %v", err)
		}
	}
}

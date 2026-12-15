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
	"reflect"
	"testing"

	"kubevirt.io/community/pkg/orgs"
)

func TestSetOrgAdmins(t *testing.T) {
	tests := []struct {
		name     string
		config   contributionReportConfig
		admins   []string
		expected map[string][]skipInactiveCheckConfig
	}{
		{
			name: "appends orgAdmins entry after existing entries",
			config: contributionReportConfig{
				SkipInactive: map[string][]skipInactiveCheckConfig{
					"kubevirt": {
						{Name: "bots", Github: []string{"kubevirt-bot"}},
					},
				},
			},
			admins: []string{"dhiller", "dollierp"},
			expected: map[string][]skipInactiveCheckConfig{
				"kubevirt": {
					{Name: "bots", Github: []string{"kubevirt-bot"}},
					{Name: "orgAdmins", Github: []string{"dhiller", "dollierp"}},
				},
			},
		},
		{
			name: "replaces stale orgAdmins entry from the config",
			config: contributionReportConfig{
				SkipInactive: map[string][]skipInactiveCheckConfig{
					"kubevirt": {
						{Name: "bots", Github: []string{"kubevirt-bot"}},
						{Name: "orgAdmins", Github: []string{"davidvossel", "brianmcarey"}},
					},
				},
			},
			admins: []string{"dhiller", "dollierp"},
			expected: map[string][]skipInactiveCheckConfig{
				"kubevirt": {
					{Name: "bots", Github: []string{"kubevirt-bot"}},
					{Name: "orgAdmins", Github: []string{"dhiller", "dollierp"}},
				},
			},
		},
		{
			name: "leaves entries of other org keys untouched",
			config: contributionReportConfig{
				SkipInactive: map[string][]skipInactiveCheckConfig{
					"kubevirt": {
						{Name: "bots", Github: []string{"kubevirt-bot"}},
					},
					"kubevirt/community": {
						{Name: "communityAdmin", Github: []string{"aburdenthehand"}},
					},
				},
			},
			admins: []string{"dhiller", "dollierp"},
			expected: map[string][]skipInactiveCheckConfig{
				"kubevirt": {
					{Name: "bots", Github: []string{"kubevirt-bot"}},
					{Name: "orgAdmins", Github: []string{"dhiller", "dollierp"}},
				},
				"kubevirt/community": {
					{Name: "communityAdmin", Github: []string{"aburdenthehand"}},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.config.setOrgAdmins("kubevirt", tt.admins)
			if !reflect.DeepEqual(tt.config.SkipInactive, tt.expected) {
				t.Errorf("setOrgAdmins() resulted in %v, expected %v", tt.config.SkipInactive, tt.expected)
			}
		})
	}
}

func TestShouldSkipWithOrgAdminsFromOrgsYaml(t *testing.T) {
	admins := []string{"dhiller", "dollierp", "kubevirt-bot"}
	tests := []struct {
		name       string
		repo       string
		userName   string
		wantSkip   bool
		wantReason string
	}{
		{
			name:       "skips admin who is not an org member with reason orgAdmins",
			repo:       "",
			userName:   "dollierp",
			wantSkip:   true,
			wantReason: "orgAdmins",
		},
		{
			name:       "skips admin case-insensitively",
			repo:       "",
			userName:   "Dollierp",
			wantSkip:   true,
			wantReason: "orgAdmins",
		},
		{
			name:     "does not skip former admin who is still a member",
			repo:     "",
			userName: "davidvossel",
			wantSkip: false,
		},
		{
			name:       "skips bot listed as admin with reason bots",
			repo:       "",
			userName:   "kubevirt-bot",
			wantSkip:   true,
			wantReason: "bots",
		},
		{
			name:     "does not skip admin on repo level checks",
			repo:     "community",
			userName: "dollierp",
			wantSkip: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &contributionReportConfig{
				SkipInactive: map[string][]skipInactiveCheckConfig{
					"kubevirt": {
						{Name: "bots", Github: []string{"kubevirt-bot"}},
					},
				},
			}
			config.setOrgAdmins("kubevirt", admins)
			shouldSkip, reason := config.ShouldSkip("kubevirt", tt.repo, tt.userName)
			if shouldSkip != tt.wantSkip {
				t.Errorf("ShouldSkip(repo: %q, user: %q) = %v, expected %v", tt.repo, tt.userName, shouldSkip, tt.wantSkip)
			}
			if reason != tt.wantReason {
				t.Errorf("ShouldSkip(repo: %q, user: %q) reason = %q, expected %q", tt.repo, tt.userName, reason, tt.wantReason)
			}
		})
	}
}

func TestOrgUsersToCheckReturnsSortedUniqueMembersAndAdmins(t *testing.T) {
	tests := []struct {
		name     string
		org      orgs.Org
		expected []string
	}{
		{
			name: "includes admins who are not listed as members",
			org: orgs.Org{
				Members: []string{"brianmcarey", "davidvossel"},
				Admins:  []string{"dollierp", "dhiller"},
			},
			expected: []string{"brianmcarey", "davidvossel", "dhiller", "dollierp"},
		},
		{
			name: "deduplicates users listed as member and admin",
			org: orgs.Org{
				Members: []string{"davidvossel"},
				Admins:  []string{"davidvossel", "dhiller"},
			},
			expected: []string{"davidvossel", "dhiller"},
		},
		{
			name:     "returns no users for an org without members or admins",
			org:      orgs.Org{},
			expected: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := orgUsersToCheck(tt.org)
			if !reflect.DeepEqual(users, tt.expected) {
				t.Errorf("orgUsersToCheck() = %v, expected %v", users, tt.expected)
			}
		})
	}
}

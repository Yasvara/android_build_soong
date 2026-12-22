// Copyright 2026 Google Inc. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var checkApiDiffRegex = regexp.MustCompile(`^\( diff -u -F '\{ \*\$' (\S+) (\S+) && diff -u -F '\{ \*\$' (\S+) (\S+) \)`)

func isExplicitCheckApiRequest(config Config) bool {
	for _, arg := range config.NinjaArgs() {
		if arg == "checkapi" || arg == "update-api" ||
			strings.HasSuffix(arg, "-check-current-api") ||
			strings.HasSuffix(arg, "-check-api") ||
			strings.HasSuffix(arg, "-update-current-api") {
			return true
		}
	}
	return false
}

// parseCheckApiPaths extracts source and generated API file paths from a
// droidstubs-generated check_api .cmd file.
func parseCheckApiPaths(cmdFile string) (srcPaths, genPaths []string, ok bool) {
	data, err := os.ReadFile(cmdFile)
	if err != nil {
		return nil, nil, false
	}
	m := checkApiDiffRegex.FindSubmatch(data)
	if len(m) != 5 {
		return nil, nil, false
	}
	return []string{string(m[1]), string(m[3])}, []string{string(m[2]), string(m[4])}, true
}

func readFailedCheckApiCmds(failedFile string) map[string]bool {
	failed := make(map[string]bool)
	data, err := os.ReadFile(failedFile)
	if err != nil {
		return failed
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			failed[line] = true
		}
	}
	return failed
}

func shouldRunCheckApiCmd(cmdFile string, cmdModTime, ninjaStartTime, lastRunTime time.Time, forceAll, prevFailed bool) bool {
	cmdModified := !cmdModTime.Before(ninjaStartTime)
	srcPaths, genPaths, parsed := parseCheckApiPaths(cmdFile)
	if !parsed {
		return forceAll || prevFailed || cmdModified
	}

	genModified := false
	for _, genPath := range genPaths {
		st, err := os.Stat(genPath)
		if err != nil {
			if os.IsNotExist(err) && !cmdModified {
				// Stale .cmd from a previously cleaned/removed target.
				return false
			}
			return true
		}
		if !st.ModTime().Before(ninjaStartTime) {
			genModified = true
		}
	}

	if forceAll || prevFailed || cmdModified || genModified {
		return true
	}

	if !lastRunTime.IsZero() {
		for _, srcPath := range srcPaths {
			st, err := os.Stat(srcPath)
			if err != nil || !st.ModTime().Before(lastRunTime) {
				return true
			}
		}
	}

	return false
}

func runCheckApi(ctx Context, config Config, ninjaStartTime time.Time) {
	if config.Environment().IsEnvTrue("WITHOUT_CHECK_API") {
		return
	}

	checkApiDir := filepath.Join(config.SoongOutDir(), "check_api")
	entries, err := os.ReadDir(checkApiDir)
	if os.IsNotExist(err) {
		return
	} else if err != nil {
		ctx.Fatalf("Failed to read check_api dir %s: %s", checkApiDir, err)
	}

	failedStateFile := filepath.Join(config.SoongOutDir(), ".check_api_failed")
	lastRunStampFile := filepath.Join(config.SoongOutDir(), ".check_api_stamp")

	previouslyFailed := readFailedCheckApiCmds(failedStateFile)
	var lastRunTime time.Time
	if st, err := os.Stat(lastRunStampFile); err == nil {
		lastRunTime = st.ModTime()
	}
	forceAll := isExplicitCheckApiRequest(config)

	var cmdFiles []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".cmd") {
			continue
		}
		name := entry.Name()
		cmdFile := filepath.Join(checkApiDir, name)
		info, err := entry.Info()
		if err != nil || shouldRunCheckApiCmd(cmdFile, info.ModTime(), ninjaStartTime, lastRunTime, forceAll, previouslyFailed[name]) {
			cmdFiles = append(cmdFiles, cmdFile)
		}
	}

	sort.Strings(cmdFiles)

	var failedCmds []string
	for _, cmdFile := range cmdFiles {
		cmd := exec.Command("bash", cmdFile)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			failedCmds = append(failedCmds, filepath.Base(cmdFile))
		}
	}

	if len(failedCmds) > 0 {
		_ = os.WriteFile(failedStateFile, []byte(strings.Join(failedCmds, "\n")+"\n"), 0666)
		ctx.Fatalf("checkapi failed")
	}

	_ = os.Remove(failedStateFile)
	_ = os.WriteFile(lastRunStampFile, nil, 0666)
}

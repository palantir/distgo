// Copyright 2016 Palantir Technologies, Inc.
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

package git

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pkg/errors"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

const Unspecified = "unspecified"

var fullDescribeRegexp = regexp.MustCompile(`^(.+)-([0-9]+)-g([0-9a-f]{40})$`)

// moduleTagPattern matches the tags of Go modules in subdirectories, which are of the form "{{dir}}/v{{version}}".
const moduleTagPattern = "*/v[0-9]*"

// ProjectVersion returns the version string for the git repository that the provided directory is in. The output is the
// output of "git describe --tags --first-parent" followed by ".dirty" if the repository currently has any uncommitted
// changes (including untracked files) as determined by "git status --porcelain". If the "git describe" output includes
// a trailing commit hash ("-g[0-9a-f]+", where [0-9a-f]+ is the commit hash), then the commit hash will be 7
// characters long even if the "git describe" operation returns a longer hash. If the output starts with the character
// 'v' followed by a digit (0-9), then the leading 'v' is trimmed. Tags of Go modules in subdirectories (such as
// "foo/v1.0.0") are ignored: use ModuleVersion for those. Returns "unspecified" if the current commit cannot be
// described.
func ProjectVersion(gitDir string) (string, error) {
	return describeVersion(gitDir, "", "--exclude="+moduleTagPattern)
}

// ProjectVersionWithPrefix works in the same manner as ProjectVersion, but only matches tags that begin with the
// provided tagPrefix. This can be useful in scenarios where a single repository contains multiple projects and tag
// prefixes (such as "@org/product@") are used to distinguish between releases of different products. The returned
// version includes the prefix.
func ProjectVersionWithPrefix(gitDir, tagPrefix string) (string, error) {
	return describeVersion(gitDir, "", fmt.Sprintf("--match=%s*", tagPrefix))
}

// ModuleVersion returns the version of the Go module in moduleDir, which is relative to gitDir. It works in the same
// manner as ProjectVersion, but only matches the tags of the module (see ModuleTagPrefix) and strips their prefix: the
// tag "foo/bar/v1.2.3" yields "1.2.3" for the module in "foo/bar". Returns ProjectVersion for the module at the root of
// the repository, without the major version rules of the go command: products often release major versions 2 and higher
// without a major version suffix in the module path.
func ModuleVersion(gitDir, moduleDir string) (string, error) {
	tagPrefix, matchArgs, err := moduleTag(gitDir, moduleDir)
	if err != nil {
		return "", err
	}
	if matchArgs == nil {
		return ProjectVersion(gitDir)
	}
	return describeVersion(gitDir, tagPrefix, matchArgs...)
}

// ModuleTagPrefix returns the prefix of the tags of the Go module in moduleDir, which is relative to gitDir. It follows
// the rules of the go command, which uses the module path in the "go.mod" file of moduleDir: "foo/v" for the module
// "example.com/repo/foo" in "foo", and also for the module "example.com/repo/foo/v2" in "foo/v2" or in "foo"; "v" for the
// module "example.com/repo/v2" in "v2". Returns an empty string for the module at the root of the repository, whose tags
// may or may not start with "v".
func ModuleTagPrefix(gitDir, moduleDir string) (string, error) {
	tagPrefix, _, err := moduleTag(gitDir, moduleDir)
	return tagPrefix, err
}

// moduleTag returns the tag prefix of the Go module in moduleDir and the "git describe" arguments that match its tags.
// The arguments are nil for the module at the root of the repository.
func moduleTag(gitDir, moduleDir string) (tagPrefix string, matchArgs []string, rErr error) {
	repoPrefix, err := CmdOutput(gitDir, "rev-parse", "--show-prefix")
	if err != nil {
		if strings.HasPrefix(strings.TrimSpace(repoPrefix), "fatal:") {
			// not in a repository: ProjectVersion reports the version as unspecified
			return "", nil, nil
		}
		return "", nil, err
	}
	dir := path.Clean(path.Join(repoPrefix, filepath.ToSlash(moduleDir)))
	if dir == "." {
		return "", nil, nil
	}

	modFileBytes, err := os.ReadFile(filepath.Join(gitDir, moduleDir, "go.mod"))
	if err != nil {
		// not a Go module: match the tags of the directory
		return dir + "/v", []string{"--match=" + dir + "/v[0-9]*"}, nil
	}
	tagDir := dir
	_, pathMajor, _ := module.SplitPathVersion(modfile.ModulePath(modFileBytes))
	if strings.HasPrefix(pathMajor, "/") {
		major := pathMajor[1:]
		// the go command removes the major version suffix of the module path from the directory of the tags
		if parent, base := path.Split(dir); base == major {
			tagDir = path.Clean(parent)
		}
		if tagDir == "." {
			return "v", []string{"--match=" + major + ".*"}, nil
		}
		return tagDir + "/v", []string{"--match=" + tagDir + "/" + major + ".*"}, nil
	}
	// a module path without a major version suffix only has versions v0 and v1
	return dir + "/v", []string{"--match=" + dir + "/v[0-9]*", "--exclude=" + dir + "/v[2-9]*", "--exclude=" + dir + "/v[1-9][0-9]*"}, nil
}

// describeVersion returns the version for the tag that "git describe" selects with the provided matching arguments.
// tagPrefix is trimmed from the selected tag before the leading 'v'.
func describeVersion(gitDir, tagPrefix string, matchArgs ...string) (string, error) {
	// use "--long" and "--abbrev=40" to ensure that output is always of the form [tag]-[0-9]+-g[0-9a-f]{40}
	result, err := CmdOutput(gitDir, append([]string{"describe", "--tags", "--first-parent", "--long", "--abbrev=40"}, matchArgs...)...)
	if err != nil {
		if strings.HasPrefix(strings.TrimSpace(result), "fatal:") {
			// if output starts with "fatal: ", treat as a Git error ("fatal: No names found, cannot describe anything.",
			// "fatal: No tags can describe '[0-9a-f]{40}'.", etc.).
			return Unspecified, nil
		}
		return "", err
	}

	matchParts := fullDescribeRegexp.FindStringSubmatch(result)
	if matchParts == nil {
		return "", errors.Errorf("output %q does not match regexp %s", result, fullDescribeRegexp.String())
	}

	result = strings.TrimPrefix(matchParts[1], tagPrefix)
	if matchParts[2] != "0" {
		// use only the first 7 characters of the hash to ensure that output is deterministic
		result += fmt.Sprintf("-%s-g%s", matchParts[2], matchParts[3][:7])
	}

	// if tag name starts with "v#", strip the leading 'v'.
	if len(result) >= 2 && result[0] == 'v' && result[1] >= '0' && result[1] <= '9' {
		result = result[1:]
	}

	// use "git status --porcelain" rather than "git describe --dirty" to ensure that the existence of untracked files
	// will cause a repository to be considered dirty.
	dirtyFiles, err := CmdOutput(gitDir, "status", "--porcelain")
	if err != nil {
		return "", err
	}
	if dirtyFiles != "" {
		result += ".dirty"
	}
	return result, nil
}

func CmdOutput(gitDir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = gitDir
	outBytes, err := cmd.CombinedOutput()
	out := string(outBytes)
	if err != nil {
		return out, errors.Wrapf(err, "command %v failed with output %v", cmd.Args, out)
	}
	return strings.TrimSpace(out), nil
}

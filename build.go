// Copyright 2015 Vadim Kravcenko
//
// Licensed under the Apache License, Version 2.0 (the "License"): you may
// not use this file except in compliance with the License. You may obtain
// a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
// WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
// License for the specific language governing permissions and limitations
// under the License.

package gojenkins

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// Build represents a Jenkins build and provides methods to interact with it.
type Build struct {
	Raw     *BuildResponse
	Job     *Job
	Jenkins *Jenkins
	Base    string
	Depth   int
}

type parameter struct {
	Name  string
	Value interface{}
}

type branch struct {
	SHA1 string
	Name string
}

// BuildRevision represents a VCS revision associated with a build.
type BuildRevision struct {
	SHA1   string   `json:"SHA1"`
	Branch []branch `json:"branch"`
}

// Builds represents build information for branches in a multi-branch project.
type Builds struct {
	BuildNumber int64         `json:"buildNumber"`
	BuildResult interface{}   `json:"buildResult"`
	Marked      BuildRevision `json:"marked"`
	Revision    BuildRevision `json:"revision"`
}

// Culprit represents a user who may have caused a build to fail.
type Culprit struct {
	AbsoluteUrl string
	FullName    string
}

type generalObj struct {
	Parameters              []parameter              `json:"parameters"`
	Causes                  []map[string]interface{} `json:"causes"`
	BuildsByBranchName      map[string]Builds        `json:"buildsByBranchName"`
	LastBuiltRevision       BuildRevision            `json:"lastBuiltRevision"`
	RemoteUrls              []string                 `json:"remoteUrls"`
	ScmName                 string                   `json:"scmName"`
	MercurialNodeName       string                   `json:"mercurialNodeName"`
	MercurialRevisionNumber string                   `json:"mercurialRevisionNumber"`
	Subdir                  interface{}              `json:"subdir"`
	Class                   string                   `json:"_class"`
	BlockedDurationMillis   int64                    `json:"blockedDurationMillis"`
	BlockedTimeMillis       int64                    `json:"blockedTimeMillis"`
	BuildableTimeMillis     int64                    `json:"buildableTimeMillis"`
	BuildingDurationMillis  int64                    `json:"buildingDurationMillis"`
	ExecutingTimeMillis     int64                    `json:"executingTimeMillis"`
	ExecutorUtilization     int64                    `json:"executorUtilization"`
	SubTaskCount            int64                    `json:"subTaskCount"`
	WaitingDurationMillis   int64                    `json:"waitingDurationMillis"`
	WaitingTimeMillis       int64                    `json:"waitingTimeMillis"`
	TotalCount              int64
	UrlName                 string
}

// TestResult represents the test results of a build.
type TestResult struct {
	Duration  float64 `json:"duration"`
	Empty     bool    `json:"empty"`
	FailCount int64   `json:"failCount"`
	PassCount int64   `json:"passCount"`
	SkipCount int64   `json:"skipCount"`
	Suites    []struct {
		Cases []struct {
			Age             int64       `json:"age"`
			ClassName       string      `json:"className"`
			Duration        float64     `json:"duration"`
			ErrorDetails    interface{} `json:"errorDetails"`
			ErrorStackTrace interface{} `json:"errorStackTrace"`
			FailedSince     int64       `json:"failedSince"`
			Name            string      `json:"name"`
			Skipped         bool        `json:"skipped"`
			SkippedMessage  interface{} `json:"skippedMessage"`
			Status          string      `json:"status"`
			Stderr          interface{} `json:"stderr"`
			Stdout          interface{} `json:"stdout"`
		} `json:"cases"`
		Duration  float64     `json:"duration"`
		ID        interface{} `json:"id"`
		Name      string      `json:"name"`
		Stderr    interface{} `json:"stderr"`
		Stdout    interface{} `json:"stdout"`
		Timestamp interface{} `json:"timestamp"`
	} `json:"suites"`
}

// BuildResponse represents the JSON response from the Jenkins API for a build.
type BuildResponse struct {
	Actions   []generalObj
	Artifacts []struct {
		DisplayPath  string `json:"displayPath"`
		FileName     string `json:"fileName"`
		RelativePath string `json:"relativePath"`
	} `json:"artifacts"`
	Building  bool   `json:"building"`
	BuiltOn   string `json:"builtOn"`
	ChangeSet struct {
		Items []struct {
			AffectedPaths []string `json:"affectedPaths"`
			Author        struct {
				AbsoluteUrl string `json:"absoluteUrl"`
				FullName    string `json:"fullName"`
			} `json:"author"`
			Comment  string `json:"comment"`
			CommitID string `json:"commitId"`
			Date     string `json:"date"`
			ID       string `json:"id"`
			Msg      string `json:"msg"`
			Paths    []struct {
				EditType string `json:"editType"`
				File     string `json:"file"`
			} `json:"paths"`
			Timestamp int64 `json:"timestamp"`
		} `json:"items"`
		Kind      string `json:"kind"`
		Revisions []struct {
			Module   string
			Revision int
		} `json:"revision"`
	} `json:"changeSet"`
	ChangeSets []struct {
		Items []struct {
			AffectedPaths []string `json:"affectedPaths"`
			Author        struct {
				AbsoluteUrl string `json:"absoluteUrl"`
				FullName    string `json:"fullName"`
			} `json:"author"`
			Comment  string `json:"comment"`
			CommitID string `json:"commitId"`
			Date     string `json:"date"`
			ID       string `json:"id"`
			Msg      string `json:"msg"`
			Paths    []struct {
				EditType string `json:"editType"`
				File     string `json:"file"`
			} `json:"paths"`
			Timestamp int64 `json:"timestamp"`
		} `json:"items"`
		Kind      string `json:"kind"`
		Revisions []struct {
			Module   string
			Revision int
		} `json:"revision"`
	} `json:"changeSets"`
	Culprits          []Culprit   `json:"culprits"`
	Description       interface{} `json:"description"`
	Duration          float64     `json:"duration"`
	EstimatedDuration float64     `json:"estimatedDuration"`
	Executor          interface{} `json:"executor"`
	DisplayName       string      `json:"displayName"`
	FullDisplayName   string      `json:"fullDisplayName"`
	ID                string      `json:"id"`
	KeepLog           bool        `json:"keepLog"`
	Number            int64       `json:"number"`
	QueueID           int64       `json:"queueId"`
	Result            string      `json:"result"`
	Timestamp         int64       `json:"timestamp"`
	URL               string      `json:"url"`
	MavenArtifacts    interface{} `json:"mavenArtifacts"`
	MavenVersionUsed  string      `json:"mavenVersionUsed"`
	FingerPrint       []FingerPrintResponse
	Runs              []struct {
		Number int64
		URL    string
	} `json:"runs"`
}

// ConsoleResponse is a chunk of console output together with the offset to resume from.
type ConsoleResponse struct {
	Content     string
	Offset      int64
	HasMoreText bool
}

// Info returns the raw BuildResponse containing all build details.
func (b *Build) Info() *BuildResponse {
	return b.Raw
}

// GetActions returns all actions associated with the build.
func (b *Build) GetActions() []generalObj {
	return b.Raw.Actions
}

// GetUrl returns the URL of the build.
func (b *Build) GetUrl() string {
	return b.Raw.URL
}

// GetBuildNumber returns the build number.
func (b *Build) GetBuildNumber() int64 {
	return b.Raw.Number
}

// GetResult returns the result status of the build (e.g., SUCCESS, FAILURE).
func (b *Build) GetResult() string {
	return b.Raw.Result
}

// GetArtifacts returns all artifacts produced by the build.
func (b *Build) GetArtifacts() []Artifact {
	artifacts := make([]Artifact, len(b.Raw.Artifacts))
	for i, artifact := range b.Raw.Artifacts {
		artifacts[i] = Artifact{
			Jenkins:  b.Jenkins,
			Build:    b,
			FileName: artifact.FileName,
			Path:     b.Base + "/artifact/" + artifact.RelativePath,
		}
	}
	return artifacts
}

// GetCulprits returns the list of users who may have caused the build to fail.
func (b *Build) GetCulprits() []Culprit {
	return b.Raw.Culprits
}

// Stop aborts a running build.
func (b *Build) Stop(ctx context.Context) (bool, error) {
	if _, err := b.Poll(ctx); err != nil {
		return false, err
	}
	if b.Raw.Building {
		response, err := b.Jenkins.Requester.Post(ctx, b.Base+"/stop", nil, nil, nil)
		if err != nil {
			return false, err
		}
		return response.StatusCode == 200, nil
	}
	return true, nil
}

// GetConsoleOutput returns the complete console output of the build.
func (b *Build) GetConsoleOutput(ctx context.Context) string {
	url := b.Base + "/consoleText"
	var content string
	_, _ = b.Jenkins.Requester.GetXML(ctx, url, &content, nil)
	return content
}

// GetConsoleOutputFromIndex returns console output starting from a specific byte offset.
// Useful for streaming logs progressively.
func (b *Build) GetConsoleOutputFromIndex(ctx context.Context, startID int64) (ConsoleResponse, error) {
	strstart := strconv.FormatInt(startID, 10)
	url := b.Base + "/logText/progressiveText"

	var console ConsoleResponse

	querymap := make(map[string]string)
	querymap["start"] = strstart
	rsp, err := b.Jenkins.Requester.Get(ctx, url, &console.Content, querymap)
	if err != nil {
		return console, err
	}

	textSize := rsp.Header.Get("X-Text-Size")
	console.HasMoreText = len(rsp.Header.Get("X-More-Data")) != 0
	console.Offset, err = strconv.ParseInt(textSize, 10, 64)
	if err != nil {
		return console, err
	}

	return console, err
}

// GetCauses returns the causes that triggered the build.
func (b *Build) GetCauses(ctx context.Context) ([]map[string]interface{}, error) {
	_, err := b.Poll(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range b.Raw.Actions {
		if a.Causes != nil {
			return a.Causes, nil
		}
	}
	return nil, errors.New("no causes")
}

// GetParameters returns the parameters used to trigger the build.
func (b *Build) GetParameters() []parameter {
	for _, a := range b.Raw.Actions {
		if a.Parameters != nil {
			return a.Parameters
		}
	}
	return nil
}

// GetInjectedEnvVars returns the environment variables injected into the build.
func (b *Build) GetInjectedEnvVars(ctx context.Context) (map[string]string, error) {
	var envVars struct {
		EnvMap map[string]string `json:"envMap"`
	}
	endpoint := b.Base + "/injectedEnvVars"
	_, err := b.Jenkins.Requester.GetJSON(ctx, endpoint, &envVars, nil)
	if err != nil {
		return envVars.EnvMap, err
	}
	return envVars.EnvMap, nil
}

// GetDownstreamBuilds returns all downstream builds triggered by this build.
func (b *Build) GetDownstreamBuilds(ctx context.Context) ([]*Build, error) {
	result := make([]*Build, 0)
	downstreamJobs, err := b.Job.GetDownstreamJobs(ctx)
	if err != nil {
		return nil, err
	}
	for _, job := range downstreamJobs {
		allBuildIDs, err := job.GetAllBuildIds(ctx)
		if err != nil {
			return nil, err
		}
		for _, buildID := range allBuildIDs {
			build, err := job.GetBuild(ctx, buildID.Number)
			if err != nil {
				return nil, err
			}
			upstreamBuild, err := build.GetUpstreamBuild(ctx)
			// older build may no longer exist, so simply ignore these
			// cannot compare only id, it can be from different job
			if err == nil && b.GetUrl() == upstreamBuild.GetUrl() {
				result = append(result, build)
				break
			}
		}
	}
	return result, nil
}

// GetDownstreamJobNames returns the names of downstream jobs that used artifacts from this build.
func (b *Build) GetDownstreamJobNames(ctx context.Context) []string {
	result := make([]string, 0)
	downstreamJobs := b.Job.GetDownstreamJobsMetadata()
	fingerprints := b.GetAllFingerPrints(ctx)
	for _, fingerprint := range fingerprints {
		for _, usage := range fingerprint.Raw.Usage {
			for _, job := range downstreamJobs {
				if job.Name == usage.Name {
					result = append(result, job.Name)
				}
			}
		}
	}
	return result
}

// GetAllFingerPrints returns all fingerprints associated with this build.
func (b *Build) GetAllFingerPrints(ctx context.Context) []*FingerPrint {
	_, _ = b.Poll(ctx)
	result := make([]*FingerPrint, len(b.Raw.FingerPrint))
	for i, f := range b.Raw.FingerPrint {
		result[i] = &FingerPrint{Jenkins: b.Jenkins, Base: "/fingerprint/", Id: f.Hash, Raw: &f}
	}
	return result
}

// GetUpstreamJob returns the job that triggered this build.
func (b *Build) GetUpstreamJob(ctx context.Context) (*Job, error) {
	causes, err := b.GetCauses(ctx)
	if err != nil {
		return nil, err
	}

	for _, cause := range causes {
		if job, ok := cause["upstreamProject"]; ok {
			return b.Jenkins.GetJob(ctx, job.(string))
		}
	}
	return nil, errors.New("unable to get an upstream job")
}

// GetUpstreamBuildNumber returns the build number of the upstream build that triggered this build.
func (b *Build) GetUpstreamBuildNumber(ctx context.Context) (int64, error) {
	causes, err := b.GetCauses(ctx)
	if err != nil {
		return 0, err
	}
	for _, cause := range causes {
		if build, ok := cause["upstreamBuild"]; ok {
			switch t := build.(type) {
			default:
				return t.(int64), nil
			case float64:
				return int64(t), nil
			}
		}
	}
	return 0, nil
}

// GetUpstreamBuild returns the upstream build that triggered this build.
func (b *Build) GetUpstreamBuild(ctx context.Context) (*Build, error) {
	job, err := b.GetUpstreamJob(ctx)
	if err != nil {
		return nil, err
	}
	if job != nil {
		buildNumber, err := b.GetUpstreamBuildNumber(ctx)
		if err != nil {
			return nil, err
		}
		if buildNumber != 0 {
			return job.GetBuild(ctx, buildNumber)
		}
	}
	return nil, errors.New("Build not found")
}

// GetMatrixRuns returns all matrix configuration builds for a matrix project build.
func (b *Build) GetMatrixRuns(ctx context.Context) ([]*Build, error) {
	_, err := b.Poll(ctx, 0)
	if err != nil {
		return nil, err
	}
	runs := b.Raw.Runs
	result := make([]*Build, len(b.Raw.Runs))
	r, _ := regexp.Compile(`job/(.*?)/(.*?)/(\d+)/`)

	for i, run := range runs {
		result[i] = &Build{Jenkins: b.Jenkins, Job: b.Job, Raw: new(BuildResponse), Depth: 1, Base: "/" + r.FindString(run.URL)}
		if _, err := result[i].Poll(ctx); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// GetResultSet returns the test results for the build.
func (b *Build) GetResultSet(ctx context.Context) (*TestResult, error) {

	url := b.Base + "/testReport"
	var report TestResult

	_, err := b.Jenkins.Requester.GetJSON(ctx, url, &report, nil)
	if err != nil {
		return nil, err
	}

	return &report, nil

}

// GetTimestamp returns the time when the build started.
func (b *Build) GetTimestamp() time.Time {
	msInt := int64(b.Raw.Timestamp)
	return time.Unix(0, msInt*int64(time.Millisecond))
}

// GetDuration returns the duration of the build in milliseconds.
func (b *Build) GetDuration() float64 {
	return b.Raw.Duration
}

// GetRevision returns the VCS revision (commit hash) associated with the build.
func (b *Build) GetRevision() string {
	vcs := b.Raw.ChangeSet.Kind

	switch vcs {
	case "git", "hg":
		for _, a := range b.Raw.Actions {
			if a.LastBuiltRevision.SHA1 != "" {
				return a.LastBuiltRevision.SHA1
			}
			if a.MercurialRevisionNumber != "" {
				return a.MercurialRevisionNumber
			}
		}
	case "svn":
		if len(b.Raw.ChangeSet.Revisions) > 0 {
			return strconv.Itoa(b.Raw.ChangeSet.Revisions[0].Revision)
		}
	}
	return ""
}

// GetRevisionBranch returns the git branch SHA1 for the build.
func (b *Build) GetRevisionBranch() (string, error) {
	vcs := b.Raw.ChangeSet.Kind
	if vcs == "git" {
		for _, a := range b.Raw.Actions {
			if len(a.LastBuiltRevision.Branch) > 0 && a.LastBuiltRevision.Branch[0].SHA1 != "" {
				return a.LastBuiltRevision.Branch[0].SHA1, nil
			}
		}
	} else {
		return "", errors.New("not a git build")
	}
	return "", errors.New("no branch found")
}

// IsGood returns true if the build completed successfully.
func (b *Build) IsGood(ctx context.Context) bool {
	return (!b.IsRunning(ctx) && b.Raw.Result == STATUS_SUCCESS)
}

// IsRunning returns true if the build is currently in progress.
func (b *Build) IsRunning(ctx context.Context) bool {
	_, err := b.Poll(ctx)
	if err != nil {
		return false
	}
	return b.Raw.Building
}

// SetDescription sets the description for the build.
func (b *Build) SetDescription(ctx context.Context, description string) error {
	data := url.Values{}
	data.Set("description", description)
	_, err := b.Jenkins.Requester.Post(ctx, b.Base+"/submitDescription", bytes.NewBufferString(data.Encode()), nil, nil)
	return err
}

// Poll for current data. Optional parameter - depth.
// More about depth here: https://wiki.jenkins-ci.org/display/JENKINS/Remote+access+API
func (b *Build) Poll(ctx context.Context, options ...interface{}) (int, error) {
	depth := "-1"

	for _, o := range options {
		switch v := o.(type) {
		case string:
			depth = v
		case int:
			depth = strconv.Itoa(v)
		case int64:
			depth = strconv.FormatInt(v, 10)
		}
	}
	if depth == "-1" {
		depth = strconv.Itoa(b.Depth)
	}

	qr := map[string]string{
		"depth": depth,
	}
	response, err := b.Jenkins.Requester.GetJSON(ctx, b.Base, b.Raw, qr)
	if err != nil {
		return 0, err
	}
	return response.StatusCode, nil
}

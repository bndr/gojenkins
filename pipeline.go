// Copyright 2017 - Tessa Nordgren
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
//
// this file implements the pipeline-stage-view API:
// https://github.com/jenkinsci/pipeline-stage-view-plugin/tree/master/rest-api

package gojenkins

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var baseURLRegex *regexp.Regexp

func init() {
	var err error
	baseURLRegex, err = regexp.Compile("(.+)/wfapi/.*$")
	if err != nil {
		panic(err)
	}
}

// PipelineRun represents a single run of a Jenkins pipeline job.
type PipelineRun struct {
	Job       *Job
	Base      string
	URLs      map[string]map[string]string `json:"_links"`
	ID        string
	Name      string
	Status    string
	StartTime int64 `json:"startTimeMillis"`
	EndTime   int64 `json:"endTimeMillis"`
	Duration  int64 `json:"durationMillis"`
	Stages    []PipelineNode
}

// PipelineNode represents a stage or step within a pipeline run.
type PipelineNode struct {
	Run                  *PipelineRun
	Base                 string
	URLs                 map[string]map[string]string `json:"_links"`
	ID                   string
	Name                 string
	ParameterDescription string
	Status               string
	StartTime            int64 `json:"startTimeMillis"`
	Duration             int64 `json:"durationMillis"`
	StageFlowNodes       []PipelineNode
	ParentNodes          []int64
}

// PipelineInputAction represents a pending input action that requires user interaction.
type PipelineInputAction struct {
	ID         string
	Message    string
	ProceedURL string
	AbortURL   string
}

// PipelineArtifact represents an artifact produced by a pipeline run.
type PipelineArtifact struct {
	ID   string
	Name string
	Path string
	URL  string
	Size int `json:"size"`
}

// PipelineNodeLog represents the console log output for a pipeline node.
type PipelineNodeLog struct {
	NodeID     string
	NodeStatus string
	Length     int64
	HasMore    bool
	Text       string
	ConsoleURL string
}

// utility function to fill in the Base fields under PipelineRun
func (run *PipelineRun) update() {
	run.Base = baseFromWFAPIHref(run.URLs["self"]["href"], run.Job)
	for i := range run.Stages {
		run.Stages[i].Run = run
		run.Stages[i].Base = baseFromWFAPIHref(run.Stages[i].URLs["self"]["href"], run.Job)
	}
}

func baseFromWFAPIHref(href string, job *Job) string {
	matches := baseURLRegex.FindStringSubmatch(href)
	if len(matches) <= 1 {
		return ""
	}

	base := matches[1]
	if job != nil && job.Jenkins != nil {
		server := strings.TrimRight(job.Jenkins.Server, "/")
		strippedServer := strings.HasPrefix(base, server)
		base = strings.TrimPrefix(base, server)
		if !strippedServer {
			if serverURL, err := url.Parse(server); err == nil {
				serverPath := strings.TrimRight(serverURL.Path, "/")
				base = strings.TrimPrefix(base, serverPath)
			}
		}
	}
	if base != "" && !strings.HasPrefix(base, "/") {
		base = "/" + base
	}
	return base
}

// GetPipelineRuns returns all pipeline runs for a pipeline job.
func (job *Job) GetPipelineRuns(ctx context.Context) (pr []PipelineRun, err error) {
	_, err = job.Jenkins.Requester.GetJSON(ctx, job.Base+"/wfapi/runs", &pr, nil)
	if err != nil {
		return nil, err
	}
	for i := range pr {
		pr[i].Job = job
		pr[i].update()
	}

	return pr, nil
}

// GetPipelineRun returns a specific pipeline run by its ID.
func (job *Job) GetPipelineRun(ctx context.Context, id string) (pr *PipelineRun, err error) {
	pr = new(PipelineRun)
	href := job.Base + "/" + id + "/wfapi/describe"
	_, err = job.Jenkins.Requester.GetJSON(ctx, href, pr, nil)
	if err != nil {
		return nil, err
	}
	pr.Job = job
	pr.update()

	return pr, nil
}

// GetPendingInputActions returns all pending input actions for a pipeline run.
func (pr *PipelineRun) GetPendingInputActions(ctx context.Context) (PIAs []PipelineInputAction, err error) {
	PIAs = make([]PipelineInputAction, 0, 1)
	href := pr.Base + "/wfapi/pendingInputActions"
	_, err = pr.Job.Jenkins.Requester.GetJSON(ctx, href, &PIAs, nil)
	if err != nil {
		return nil, err
	}

	return PIAs, nil
}

// GetArtifacts returns all artifacts produced by a pipeline run.
func (pr *PipelineRun) GetArtifacts(ctx context.Context) (artifacts []PipelineArtifact, err error) {
	artifacts = make([]PipelineArtifact, 0)
	href := pr.Base + "/wfapi/artifacts"
	_, err = pr.Job.Jenkins.Requester.GetJSON(ctx, href, &artifacts, nil)
	if err != nil {
		return nil, err
	}

	return artifacts, nil
}

// GetNode returns a specific pipeline node by its ID.
func (pr *PipelineRun) GetNode(ctx context.Context, id string) (node *PipelineNode, err error) {
	node = new(PipelineNode)
	href := pr.Base + "/execution/node/" + id + "/wfapi/describe"
	_, err = pr.Job.Jenkins.Requester.GetJSON(ctx, href, node, nil)
	if err != nil {
		return nil, err
	}
	node.Run = pr
	href = node.URLs["self"]["href"]
	if matches := baseURLRegex.FindStringSubmatch(href); len(matches) > 1 {
		node.Base = matches[1]
	}

	return node, nil
}

// GetLog returns the console log output for a pipeline node.
func (node *PipelineNode) GetLog(ctx context.Context) (log *PipelineNodeLog, err error) {
	log = new(PipelineNodeLog)
	href := node.Base + "/wfapi/log"
	fmt.Println(href)
	_, err = node.Run.Job.Jenkins.Requester.GetJSON(ctx, href, log, nil)
	if err != nil {
		return nil, err
	}

	return log, nil
}
